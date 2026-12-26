package flickr

import (
	"context"
	"net/url"
	"path"
	"strings"
)

func (c *Client) GetSizes(ctx context.Context, photoID string) ([]Size, error) {
	params := map[string]string{
		"photo_id": photoID,
	}

	var result struct {
		Sizes struct {
			Size []Size `json:"size"`
		} `json:"sizes"`
	}

	if err := c.Call(ctx, "flickr.photos.getSizes", params, &result); err != nil {
		return nil, err
	}

	return result.Sizes.Size, nil
}

func (c *Client) GetExif(ctx context.Context, photoID string) (*ExifData, error) {
	params := map[string]string{
		"photo_id": photoID,
	}

	var result ExifResponse
	if err := c.Call(ctx, "flickr.photos.getExif", params, &result); err != nil {
		return nil, err
	}

	return &result.Photo, nil
}

// GetVideoStreams requires an API key with video permissions.
func (c *Client) GetVideoStreams(ctx context.Context, photoID string) ([]VideoStream, error) {
	params := map[string]string{
		"photo_id": photoID,
	}

	var result struct {
		Streams struct {
			Stream []VideoStream `json:"stream"`
		} `json:"streams"`
	}

	if err := c.Call(ctx, "flickr.video.getStreamInfo", params, &result); err != nil {
		return nil, err
	}

	return result.Streams.Stream, nil
}

func normalizeURLExtension(ext string) string {
	if ext == "" || len(ext) > 5 {
		return ""
	}
	upper := false
	for i := 0; i < len(ext); i++ {
		if ext[i] >= 'A' && ext[i] <= 'Z' {
			upper = true
			break
		}
	}
	if upper {
		ext = strings.ToLower(ext)
	}
	if ext == "jpeg" {
		return "jpg"
	}
	return ext
}

// DeriveExtension resolves the file extension from the URL, media type, or
// original format, defaulting to jpg for photos and mp4 for videos.
func DeriveExtension(sourceURL, media, originalFormat string) string {
	if sourceURL != "" {
		if strings.IndexByte(sourceURL, '%') >= 0 {
			if u, err := url.Parse(sourceURL); err == nil {
				if ext := normalizeURLExtension(strings.TrimPrefix(path.Ext(u.Path), ".")); ext != "" {
					return ext
				}
			}
		} else {
			end := len(sourceURL)
			if i := strings.IndexByte(sourceURL, '?'); i >= 0 {
				end = i
			}
			if i := strings.IndexByte(sourceURL, '#'); i >= 0 && i < end {
				end = i
			}

			dot := -1
			for i := end - 1; i >= 0 && dot < 0; i-- {
				if sourceURL[i] == '/' {
					break
				}
				if sourceURL[i] == '.' {
					dot = i
				}
			}

			if dot >= 0 && dot+1 < end {
				if ext := normalizeURLExtension(sourceURL[dot+1 : end]); ext != "" {
					return ext
				}
			}
		}
	}

	if originalFormat != "" {
		of := strings.ToLower(strings.TrimSpace(originalFormat))
		switch of {
		case "jpeg":
			return "jpg"
		default:
			return of
		}
	}

	if media == "video" {
		return "mp4"
	}
	return "jpg"
}

// BestSizeURL prefers url_o > url_k > url_l > url_m > url_s.
func BestSizeURL(p *PhotoListItem) string {
	if p.URLO != "" {
		return p.URLO
	}
	if p.URLK != "" {
		return p.URLK
	}
	if p.URLL != "" {
		return p.URLL
	}
	if p.URLM != "" {
		return p.URLM
	}
	if p.URLS != "" {
		return p.URLS
	}
	return ""
}
