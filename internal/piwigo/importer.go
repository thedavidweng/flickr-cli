package piwigo

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/thedavidweng/flickr-cli/internal/flickr"
	"github.com/thedavidweng/flickr-cli/internal/model"
	"github.com/thedavidweng/flickr-cli/internal/output"
)

// Importer runs the Piwigo import.
type Importer struct {
	Events    *output.EventWriter
	Profile   string
	RequestID string
	Flickr    flickr.FlickrAPI
}

// Import runs the Piwigo import.
func (i *Importer) Import(ctx context.Context, opts *ImportOptions) (*ImportSummary, error) {
	client := NewClient(opts.URL, opts.Username, opts.Password)
	summary := &ImportSummary{}

	err := walkPiwigoPages(ctx, client, opts.Dedupe == "checksum", func(page *piwigoPage) bool {
		for idx := range page.images {
			img := &page.images[idx]
			summary.Planned++

			if opts.Limit > 0 && summary.Succeeded >= opts.Limit {
				return true
			}

			if opts.Dedupe == "checksum" && img.MD5Sum != "" {
				if page.existsErr != nil {
					i.Events.Emit(&model.Event{
						Type:    "import_warning",
						PhotoID: img.ID,
						Message: fmt.Sprintf("dedup check failed, proceeding with upload: %v", page.existsErr),
					})
				} else if page.exists[img.MD5Sum] {
					summary.Skipped++
					i.Events.Emit(&model.Event{
						Type:    string(StateSkippedExist),
						PhotoID: img.ID,
						Message: "already exists (checksum match)",
					})
					continue
				}
			}

			imageURL := fmt.Sprintf("%s/upload/%s", opts.URL, img.File)
			tmpFile, err := downloadToTemp(ctx, imageURL)
			if err != nil {
				summary.Failed++
				i.Events.Emit(&model.Event{
					Type:    string(StateFailed),
					PhotoID: img.ID,
					Message: fmt.Sprintf("download failed: %v", err),
				})
				continue
			}

			tags := Tags(img)
			albums := albumsFromMap(img, page.categoryMap, opts.AlbumPrefix, opts.ImportAlbum)
			uploadOpts := flickr.UploadOptions{
				Title:       img.Name,
				Description: img.Comment,
				Tags:        tags,
			}

			result, err := i.Flickr.Upload(ctx, tmpFile, &uploadOpts)
			if err != nil {
				_ = os.Remove(tmpFile)
				summary.Failed++
				i.Events.Emit(&model.Event{
					Type:    string(StateFailed),
					PhotoID: img.ID,
					Message: fmt.Sprintf("upload failed: %v", err),
				})
				continue
			}

			for _, albumName := range albums {
				if err := i.Flickr.AddToAlbum(ctx, albumName, result.PhotoID); err != nil {
					i.Events.Emit(&model.Event{
						Type:    "import_warning",
						PhotoID: img.ID,
						Message: fmt.Sprintf("failed to add to album %s: %v", albumName, err),
					})
				}
			}

			if img.Latitude != 0 || img.Longitude != 0 {
				geoParams := map[string]string{
					"photo_id": result.PhotoID,
					"lat":      fmt.Sprintf("%f", img.Latitude),
					"lon":      fmt.Sprintf("%f", img.Longitude),
				}
				if err := i.Flickr.Call(ctx, "flickr.photos.geo.setLocation", geoParams, nil); err != nil {
					i.Events.Emit(&model.Event{
						Type:    string(StateGeoDone),
						PhotoID: img.ID,
						Message: fmt.Sprintf("geo-location transfer failed: %v", err),
					})
				}
			}

			summary.Succeeded++
			i.Events.Emit(&model.Event{
				Type:    string(StateDone),
				PhotoID: img.ID,
				Message: fmt.Sprintf("uploaded as %s", result.PhotoID),
			})
			_ = os.Remove(tmpFile)
		}
		return false
	})
	if err != nil {
		return nil, err
	}

	return summary, nil
}

// Plan walks the Piwigo tree read-only and reports the imports that would run.
func (i *Importer) Plan(ctx context.Context, opts *ImportOptions) (*ImportPlan, error) {
	client := NewClient(opts.URL, opts.Username, opts.Password)
	plan := &ImportPlan{}
	albums := map[string]bool{}

	err := walkPiwigoPages(ctx, client, opts.Dedupe == "checksum", func(page *piwigoPage) bool {
		for idx := range page.images {
			img := &page.images[idx]

			if opts.Limit > 0 && plan.PlannedPhotos >= opts.Limit {
				return true
			}

			if opts.Dedupe == "checksum" && img.MD5Sum != "" && page.existsErr == nil && page.exists[img.MD5Sum] {
				plan.Skipped++
				continue
			}

			plan.PlannedPhotos++
			for _, name := range albumsFromMap(img, page.categoryMap, opts.AlbumPrefix, opts.ImportAlbum) {
				albums[name] = true
			}
		}
		return false
	})
	if err != nil {
		return nil, err
	}

	plan.PlannedAlbums = len(albums)
	return plan, nil
}

type piwigoPage struct {
	images      []ImageInfo
	categoryMap map[string]string
	exists      map[string]bool
	existsErr   error
}

func walkPiwigoPages(ctx context.Context, client *Client, batchDedupe bool, visit func(*piwigoPage) bool) error {
	if err := client.Login(ctx); err != nil {
		return fmt.Errorf("piwigo login: %w", err)
	}

	categories, err := client.GetCategories(ctx)
	if err != nil {
		return fmt.Errorf("getting categories: %w", err)
	}
	categoryMap := buildCategoryMap(categories)

	for _, cat := range categories {
		if cat.NbImages == 0 {
			continue
		}

		pageNumber := 1
		perPage := 100
		for {
			images, totalPages, err := client.GetCategoryImages(ctx, cat.ID, pageNumber, perPage)
			if err != nil {
				return fmt.Errorf("getting images for category %s: %w", cat.ID, err)
			}

			page := &piwigoPage{
				images:      images,
				categoryMap: categoryMap,
			}
			if batchDedupe {
				md5Batch := make([]string, 0, len(images))
				for idx := range images {
					if images[idx].MD5Sum != "" {
						md5Batch = append(md5Batch, images[idx].MD5Sum)
					}
				}
				if len(md5Batch) > 0 {
					page.exists, page.existsErr = client.ImageExists(ctx, md5Batch)
				}
			}

			if visit(page) {
				return nil
			}
			if pageNumber >= totalPages {
				break
			}
			pageNumber++
		}
	}

	return nil
}

// downloadToTemp downloads a URL to a temporary file.
func downloadToTemp(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}

	resp, err := HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("downloading: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	tmpFile, err := os.CreateTemp("", "piwigo-*.jpg")
	if err != nil {
		return "", err
	}
	defer func() { _ = tmpFile.Close() }()

	if _, err := io.Copy(tmpFile, resp.Body); err != nil {
		_ = os.Remove(tmpFile.Name())
		return "", err
	}

	return tmpFile.Name(), nil
}
