package flickr

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// flickrResponse is the common wrapper for Flickr REST responses.
type flickrResponse struct {
	Stat    string `json:"stat"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var (
	flickrFailMarker  = []byte(`"fail"`)
	jsonUnicodeEscape = []byte(`\u`)
)

// CallRaw makes a REST API call and returns the raw JSON response.
// It retries on HTTP 5xx status codes up to c.Retries times with exponential backoff.
func (c *Client) CallRaw(ctx context.Context, method string, params map[string]string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := c.callWithRetry(ctx, method, params, func(body []byte) error {
		if !json.Valid(body) {
			var v any
			if err := json.Unmarshal(body, &v); err != nil {
				return fmt.Errorf("parsing response: %w", err)
			}
			return fmt.Errorf("parsing response: invalid JSON")
		}
		if bytes.Contains(body, flickrFailMarker) || bytes.Contains(body, jsonUnicodeEscape) {
			var fr flickrResponse
			if err := json.Unmarshal(body, &fr); err != nil {
				return fmt.Errorf("parsing response: %w", err)
			}
			if fr.Stat == "fail" {
				return &FlickrError{
					Method: method,
					Code:   fr.Code,
					Msg:    fr.Message,
					Stat:   fr.Stat,
				}
			}
		}
		raw = json.RawMessage(body)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return raw, nil
}

func (c *Client) callWithRetry(ctx context.Context, method string, params map[string]string, process func([]byte) error) error {
	maxAttempts := 1 + c.Retries

	var lastErr error
	for attempt := range maxAttempts {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * 100 * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
		}

		body, err, retry := c.callRawOnce(ctx, method, params)
		if err == nil {
			return process(body)
		}
		lastErr = err
		if !retry {
			return err
		}
	}
	return lastErr
}

// callRawOnce performs a single REST API call attempt.
// It returns (raw, nil, false) on success, or (nil, err, true) if the error is retryable.
func (c *Client) callRawOnce(ctx context.Context, method string, params map[string]string) (json.RawMessage, error, bool) {
	if err := c.waitForRateLimit(ctx); err != nil {
		return nil, err, false
	}

	form := url.Values{}
	form.Set("method", method)
	form.Set("api_key", c.APIKey)
	form.Set("format", "json")
	form.Set("nojsoncallback", "1")
	for k, v := range params {
		form.Set(k, v)
	}

	var (
		req *http.Request
		err error
	)

	if c.IsAuthenticated() {
		signer := c.Signer()
		oauthParams, signErr := signer.Sign("POST", c.Endpoints.REST, form)
		if signErr != nil {
			return nil, fmt.Errorf("signing request: %w", signErr), false
		}

		req, err = http.NewRequestWithContext(ctx, "POST", c.Endpoints.REST, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, fmt.Errorf("creating request: %w", err), false
		}
		req.Header.Set("Authorization", AuthorizationHeader(oauthParams))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		reqURL := c.Endpoints.REST + "?" + form.Encode()
		req, err = http.NewRequestWithContext(ctx, "GET", reqURL, http.NoBody)
		if err != nil {
			return nil, fmt.Errorf("creating request: %w", err), false
		}
	}

	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("API call %s: %w", method, err), true
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err), false
	}

	if resp.StatusCode != http.StatusOK {
		flickrErr := &FlickrError{
			Method: method,
			Code:   resp.StatusCode,
			Msg:    fmt.Sprintf("HTTP %d: %s", resp.StatusCode, string(body)),
			Stat:   "http_error",
		}
		retryable := resp.StatusCode == 429 || resp.StatusCode >= 500
		if resp.StatusCode == 429 {
			if ra := resp.Header.Get("Retry-After"); ra != "" {
				if secs, err := strconv.Atoi(ra); err == nil {
					wait := min(time.Duration(secs)*time.Second, 60*time.Second)
					flickrErr.RetryAfter = wait
					select {
					case <-ctx.Done():
						return nil, ctx.Err(), false
					case <-time.After(wait):
					}
				}
			}
		}
		return nil, flickrErr, retryable
	}

	return body, nil, false
}

// Call makes a REST API call and decodes the response into out.
func (c *Client) Call(ctx context.Context, method string, params map[string]string, out any) error {
	if out == nil {
		_, err := c.CallRaw(ctx, method, params)
		return err
	}
	return c.callWithRetry(ctx, method, params, func(body []byte) error {
		if bytes.Contains(body, flickrFailMarker) || bytes.Contains(body, jsonUnicodeEscape) {
			var fr flickrResponse
			if err := json.Unmarshal(body, &fr); err == nil && fr.Stat == "fail" {
				return &FlickrError{
					Method: method,
					Code:   fr.Code,
					Msg:    fr.Message,
					Stat:   fr.Stat,
				}
			}
		}
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decoding response for %s: %w", method, err)
		}
		return nil
	})
}

// TestLogin tests if the current credentials are valid.
func (c *Client) TestLogin(ctx context.Context) (*LoginInfo, error) {
	var result struct {
		User struct {
			ID       string `json:"id"`
			Username struct {
				Content string `json:"_content"`
			} `json:"username"`
		} `json:"user"`
	}
	if err := c.Call(ctx, "flickr.test.login", nil, &result); err != nil {
		return nil, err
	}
	return &LoginInfo{
		UserNSID: result.User.ID,
		Username: result.User.Username.Content,
	}, nil
}

// TestEcho tests the API connection.
func (c *Client) TestEcho(ctx context.Context) error {
	return c.Call(ctx, "flickr.test.echo", nil, nil)
}
