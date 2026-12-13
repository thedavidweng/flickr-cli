package flickr

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// UploadOptions contains options for uploading a photo.
type UploadOptions struct {
	Title       string
	Description string
	Tags        []string
	IsPublic    bool
	IsFriend    bool
	IsFamily    bool
	SafetyLevel int
	ContentType int
	Hidden      int
}

// UploadResult is the result of a successful upload.
type UploadResult struct {
	PhotoID string
}

// flickrUploadResponse is the XML response from the upload endpoint.
type flickrUploadResponse struct {
	XMLName xml.Name `xml:"rsp"`
	Stat    string   `xml:"stat,attr"`
	Err     struct {
		Code    int    `xml:"code,attr"`
		Message string `xml:"msg,attr"`
	} `xml:"err"`
	Photoid struct {
		ID string `xml:",chardata"`
	} `xml:"photoid"`
}

type uploadField struct {
	key    string
	value  string
	signed bool
}

func uploadFormFields(filePath string, opts *UploadOptions) []uploadField {
	title := opts.Title
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))
	}

	fields := make([]uploadField, 0, 9)
	fields = append(fields, uploadField{key: "title", value: title, signed: true})
	if opts.Description != "" {
		fields = append(fields, uploadField{key: "description", value: opts.Description, signed: true})
	}
	if len(opts.Tags) > 0 {
		fields = append(fields, uploadField{key: "tags", value: strings.Join(opts.Tags, " "), signed: true})
	}
	fields = append(fields,
		uploadField{key: "is_public", value: boolToNum(opts.IsPublic), signed: true},
		uploadField{key: "is_friend", value: boolToNum(opts.IsFriend), signed: true},
		uploadField{key: "is_family", value: boolToNum(opts.IsFamily), signed: true},
	)
	if opts.SafetyLevel > 0 {
		fields = append(fields, uploadField{key: "safety_level", value: strconv.Itoa(opts.SafetyLevel)})
	}
	if opts.ContentType > 0 {
		fields = append(fields, uploadField{key: "content_type", value: strconv.Itoa(opts.ContentType)})
	}
	if opts.Hidden > 0 {
		fields = append(fields, uploadField{key: "hidden", value: strconv.Itoa(opts.Hidden)})
	}
	return fields
}

func writeUploadForm(writer *multipart.Writer, f io.Reader, filePath string, fields []uploadField) error {
	part, err := writer.CreateFormFile("photo", filepath.Base(filePath))
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, f); err != nil {
		return err
	}
	for _, field := range fields {
		if err := writer.WriteField(field.key, field.value); err != nil {
			return err
		}
	}
	return nil
}

func writeUploadFormAsync(pw *io.PipeWriter, writer *multipart.Writer, f io.ReadCloser, filePath string, fields []uploadField) {
	go func() {
		defer func() { _ = f.Close() }()
		err := writeUploadForm(writer, f, filePath, fields)
		if closeErr := writer.Close(); err == nil {
			err = closeErr
		}
		_ = pw.CloseWithError(err)
	}()
}

// Upload uploads a photo to Flickr.
func (c *Client) Upload(ctx context.Context, filePath string, opts *UploadOptions) (*UploadResult, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("opening file: %w", err)
	}
	fields := uploadFormFields(filePath, opts)
	sigParams := make(map[string][]string, 6)
	for _, field := range fields {
		if field.signed {
			sigParams[field.key] = []string{field.value}
		}
	}

	signer := c.Signer()
	oauthParams, err := signer.Sign("POST", c.Endpoints.Upload, sigParams)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("signing upload: %w", err)
	}

	pr, pw := io.Pipe()
	writer := multipart.NewWriter(pw)
	req, err := http.NewRequestWithContext(ctx, "POST", c.Endpoints.Upload, pr)
	if err != nil {
		_ = f.Close()
		_ = pr.Close()
		_ = pw.Close()
		return nil, fmt.Errorf("creating request: %w", err)
	}
	boundary := writer.Boundary()
	req.GetBody = func() (io.ReadCloser, error) {
		replayFile, err := os.Open(filePath)
		if err != nil {
			return nil, err
		}
		replayReader, replayPipeWriter := io.Pipe()
		replayWriter := multipart.NewWriter(replayPipeWriter)
		if err := replayWriter.SetBoundary(boundary); err != nil {
			_ = replayFile.Close()
			_ = replayReader.Close()
			_ = replayPipeWriter.Close()
			return nil, fmt.Errorf("setting multipart boundary: %w", err)
		}
		writeUploadFormAsync(replayPipeWriter, replayWriter, replayFile, filePath, fields)
		return replayReader, nil
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", AuthorizationHeader(oauthParams))
	req.Header.Set("User-Agent", c.UserAgent)

	writeUploadFormAsync(pw, writer, f, filePath, fields)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("uploading: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upload failed: HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	var uploadResp flickrUploadResponse
	if err := xml.Unmarshal(respBody, &uploadResp); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}

	if uploadResp.Stat != "ok" {
		return nil, &FlickrError{
			Method: "upload",
			Code:   uploadResp.Err.Code,
			Msg:    uploadResp.Err.Message,
			Stat:   uploadResp.Stat,
		}
	}

	if uploadResp.Photoid.ID == "" {
		return nil, fmt.Errorf("upload succeeded but no photo ID returned")
	}

	return &UploadResult{
		PhotoID: uploadResp.Photoid.ID,
	}, nil
}

// AddToAlbum adds a photo to an album/photoset.
func (c *Client) AddToAlbum(ctx context.Context, albumID, photoID string) error {
	params := map[string]string{
		"photoset_id": albumID,
		"photo_id":    photoID,
	}
	return c.Call(ctx, "flickr.photosets.addPhoto", params, nil)
}

// boolToNum converts a boolean to Flickr's "0"/"1" string representation.
func boolToNum(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
