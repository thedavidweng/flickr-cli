package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

// DownloadItem represents a photo to download.
type DownloadItem struct {
	PhotoID          string
	FilePath         string
	MetadataPathJSON string
	MetadataPathYAML string
	SizeLabel        string
	Media            string // "photo" or "video" (from extras)
	OriginalFormat   string // e.g. "jpg", "png" (from extras)
	URLO             string
	URLK             string
}

// DownloadOptions configures the downloader.
type DownloadOptions struct {
	Force    bool
	Size     string
	SizeMax  int
	Exif     bool
	Metadata string
}

// DownloadSummary is the result of a download operation.
type DownloadSummary struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
	Skipped   int `json:"skipped"`
	Failed    int `json:"failed"`
}

// downloadResult indicates whether a file was downloaded or skipped.
type downloadResult int

const (
	downloadCompleted downloadResult = iota
	downloadSkipped
	downloadFailed
)

var copyBufferPool = sync.Pool{
	New: func() any { return new([64 << 10]byte) },
}

// Downloader handles downloading photos.
type Downloader struct {
	HTTP        *http.Client
	Client      flickr.FlickrAPI
	Concurrency int
	Events      *output.EventWriter
}

// Download downloads photos and metadata concurrently.
func (d *Downloader) Download(ctx context.Context, items []DownloadItem, opts DownloadOptions) (*DownloadSummary, error) {
	summary := &DownloadSummary{
		Total: len(items),
	}

	workers := max(d.Concurrency, 1)

	ch := make(chan *DownloadItem, len(items))
	for i := range items {
		ch <- &items[i]
	}
	close(ch)

	var mu sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Go(func() {
			for item := range ch {
				result, err := d.downloadItem(ctx, item, opts)
				if err != nil {
					mu.Lock()
					summary.Failed++
					mu.Unlock()
					d.Events.Emit(&model.Event{
						Type:    "download_failed",
						PhotoID: item.PhotoID,
						Message: err.Error(),
					})
					continue
				}
				mu.Lock()
				if result == downloadSkipped {
					summary.Skipped++
				} else {
					summary.Completed++
				}
				mu.Unlock()
			}
		})
	}

	wg.Wait()
	return summary, nil
}

func (d *Downloader) downloadItem(ctx context.Context, item *DownloadItem, opts DownloadOptions) (downloadResult, error) {
	if !opts.Force {
		if _, err := os.Stat(item.FilePath); err == nil {
			return downloadSkipped, nil
		}
	}

	var downloadURL string
	var media string
	sizeLabel := opts.Size
	if sizeLabel == "" {
		sizeLabel = item.SizeLabel
	}

	if item.Media != "video" && opts.SizeMax == 0 {
		switch sizeLabel {
		case "original", "o":
			downloadURL = item.URLO
		case "k":
			downloadURL = item.URLK
		}
		if downloadURL != "" {
			media = item.Media
		}
	}

	if item.Media == "video" {
		streams, err := d.Client.GetVideoStreams(ctx, item.PhotoID)
		if err != nil {
			log.Printf("download %s: GetVideoStreams failed, falling back to getSizes: %v", item.PhotoID, err)
		} else if len(streams) > 0 {
			best, err := flickr.SelectBestStream(streams)
			if err != nil {
				log.Printf("download %s: SelectBestStream failed, falling back to getSizes: %v", item.PhotoID, err)
			} else {
				downloadURL = best.Source
				media = "video"
			}
		}
	}

	if downloadURL == "" {
		sizes, err := d.Client.GetSizes(ctx, item.PhotoID)
		if err != nil {
			return downloadFailed, fmt.Errorf("getting sizes: %w", err)
		}

		var size flickr.Size
		if opts.SizeMax > 0 {
			size, err = flickr.SelectSizeByMaxDimension(sizes, opts.SizeMax)
		} else {
			size, err = flickr.SelectSize(sizes, sizeLabel)
		}
		if err != nil {
			return downloadFailed, fmt.Errorf("selecting size: %w", err)
		}
		downloadURL = size.Source
		media = size.Media
	}

	actualExt := flickr.DeriveExtension(downloadURL, media, item.OriginalFormat)
	item.FilePath = replaceExt(item.FilePath, actualExt)
	if item.MetadataPathJSON != "" {
		item.MetadataPathJSON = item.FilePath + ".json"
	}
	if item.MetadataPathYAML != "" {
		item.MetadataPathYAML = item.FilePath + ".yaml"
	}

	dir := filepath.Dir(item.FilePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return downloadFailed, fmt.Errorf("creating dir: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, http.NoBody)
	if err != nil {
		return downloadFailed, fmt.Errorf("creating download request: %w", err)
	}
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return downloadFailed, fmt.Errorf("downloading: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return downloadFailed, fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	tmpPath := item.FilePath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return downloadFailed, fmt.Errorf("creating file: %w", err)
	}

	copyBuffer, ok := copyBufferPool.Get().(*[64 << 10]byte)
	if !ok {
		copyBuffer = new([64 << 10]byte)
	}
	_, copyErr := io.CopyBuffer(f, resp.Body, copyBuffer[:])
	copyBufferPool.Put(copyBuffer)
	if copyErr != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return downloadFailed, fmt.Errorf("writing file: %w", copyErr)
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return downloadFailed, err
	}

	if err := os.Rename(tmpPath, item.FilePath); err != nil {
		return downloadFailed, err
	}

	if item.MetadataPathJSON != "" || item.MetadataPathYAML != "" {
		d.writeSidecars(ctx, item, opts.Exif)
	}

	return downloadCompleted, nil
}

// replaceExt replaces the file extension in a path.
func replaceExt(filePath, newExt string) string {
	ext := filepath.Ext(filePath)
	if ext == "" {
		return filePath + "." + newExt
	}
	return filePath[:len(filePath)-len(ext)] + "." + newExt
}

func (d *Downloader) writeSidecars(ctx context.Context, item *DownloadItem, includeExif bool) {
	params := map[string]string{"photo_id": item.PhotoID}
	var info map[string]any
	var infoErr error
	var exifData *flickr.ExifData
	var exifErr error

	if includeExif {
		var wg sync.WaitGroup
		wg.Go(func() {
			exifData, exifErr = d.Client.GetExif(ctx, item.PhotoID)
		})
		infoErr = d.Client.Call(ctx, "flickr.photos.getInfo", params, &info)
		wg.Wait()
	} else {
		infoErr = d.Client.Call(ctx, "flickr.photos.getInfo", params, &info)
	}

	if infoErr != nil {
		log.Printf("download %s: writeSidecars getInfo failed: %v", item.PhotoID, infoErr)
		return
	}
	if includeExif {
		if exifErr != nil {
			log.Printf("download %s: writeSidecars GetExif failed: %v", item.PhotoID, exifErr)
		} else {
			info["exif"] = exifData
		}
	}

	// Clean up Flickr's {"_content": "value"} pattern for cleaner sidecars
	if cleaned, ok := flickr.CleanContent(info).(map[string]any); ok {
		info = cleaned
	}

	if item.MetadataPathJSON != "" {
		data, err := json.MarshalIndent(info, "", "  ")
		if err != nil {
			log.Printf("download %s: writeSidecars JSON marshal failed: %v", item.PhotoID, err)
		} else if err := os.WriteFile(item.MetadataPathJSON, data, 0o644); err != nil {
			log.Printf("download %s: writeSidecars JSON write failed: %v", item.PhotoID, err)
		}
	}
	if item.MetadataPathYAML != "" {
		data, err := yaml.Marshal(info)
		if err != nil {
			log.Printf("download %s: writeSidecars YAML marshal failed: %v", item.PhotoID, err)
		} else if err := os.WriteFile(item.MetadataPathYAML, data, 0o644); err != nil {
			log.Printf("download %s: writeSidecars YAML write failed: %v", item.PhotoID, err)
		}
	}
}
