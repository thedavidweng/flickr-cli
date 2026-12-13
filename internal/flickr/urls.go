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

// DeriveExtension resolves the file extension from the URL, media type, or
// original format, defaulting to jpg for photos and mp4 for videos.
func DeriveExtension(sourceURL, media, originalFormat string) string {
	if sourceURL != "" {
		if u, err := url.Parse(sourceURL); err == nil {
			ext := strings.TrimPrefix(strings.ToLower(path.Ext(u.Path)), ".")
			if ext != "" && len(ext) <= 5 {
				switch ext {
				case "jpeg":
					return "jpg"
				default:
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
