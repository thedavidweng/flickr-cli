package flickr

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Client is the Flickr API client.
type Client struct {
	APIKey          string
	APISecret       string
	OAuthToken      string
	OAuthSecret     string
	HTTP            *http.Client
	UserAgent       string
	Endpoints       Endpoints
	Retries         int
	RequestInterval time.Duration // minimum interval between API calls (0 = no delay)
	lastCallTime    time.Time
	rateMu          sync.Mutex
}

// NewClient creates a new Flickr client with default settings.
func NewClient(apiKey, apiSecret, oauthToken, oauthSecret string) *Client {
	baseTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		baseTransport = &http.Transport{}
	}
	transport := baseTransport.Clone()
	transport.MaxIdleConns = 64
	transport.MaxIdleConnsPerHost = 16
	transport.IdleConnTimeout = 90 * time.Second
	return &Client{
		APIKey:      apiKey,
		APISecret:   apiSecret,
		OAuthToken:  oauthToken,
		OAuthSecret: oauthSecret,
		HTTP: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		UserAgent: "flickr-cli/1.0",
		Endpoints: DefaultEndpoints(),
	}
}

// IsAuthenticated returns true if the client has OAuth credentials.
func (c *Client) IsAuthenticated() bool {
	return c.OAuthToken != "" && c.OAuthSecret != ""
}

// waitForRateLimit enforces the minimum interval between API calls.
// It respects context cancellation to avoid hanging on Ctrl+C.
func (c *Client) waitForRateLimit(ctx context.Context) error {
	if c.RequestInterval <= 0 {
		return nil
	}
	c.rateMu.Lock()
	defer c.rateMu.Unlock()
	elapsed := time.Since(c.lastCallTime)
	if elapsed < c.RequestInterval {
		wait := c.RequestInterval - elapsed
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	c.lastCallTime = time.Now()
	return nil
}

// Signer returns an OAuthSigner for this client.
func (c *Client) Signer() OAuthSigner {
	return NewOAuthSigner(OAuthCredentials{
		ConsumerKey:    c.APIKey,
		ConsumerSecret: c.APISecret,
		Token:          c.OAuthToken,
		TokenSecret:    c.OAuthSecret,
	})
}

func (c *Client) postOAuthForm(ctx context.Context, endpoint string, signParams, form url.Values, operation string) (url.Values, error) {
	signer := c.Signer()
	oauthParams, err := signer.Sign("POST", endpoint, signParams)
	if err != nil {
		return nil, fmt.Errorf("signing %s: %w", operation, err)
	}

	var requestBody io.Reader = http.NoBody
	if len(form) > 0 {
		requestBody = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, requestBody)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Authorization", AuthorizationHeader(oauthParams))
	req.Header.Set("User-Agent", c.UserAgent)
	if len(form) > 0 {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("posting OAuth form: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s failed: %s %s", operation, resp.Status, string(body))
	}

	values, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}
	return values, nil
}

// RequestToken obtains a request token from Flickr.
func (c *Client) RequestToken(ctx context.Context, callback string) (*RequestTokenResponse, error) {
	params := url.Values{
		"oauth_callback": {callback},
	}
	values, err := c.postOAuthForm(ctx, c.Endpoints.RequestToken, params, nil, "request token")
	if err != nil {
		return nil, err
	}

	return &RequestTokenResponse{
		Token:             values.Get("oauth_token"),
		TokenSecret:       values.Get("oauth_token_secret"),
		CallbackConfirmed: values.Get("oauth_callback_confirmed") == "true",
	}, nil
}

// AuthorizationURL returns the URL for user authorization.
func (c *Client) AuthorizationURL(token, perms string) string {
	params := url.Values{
		"oauth_token": {token},
	}
	if perms != "" {
		params.Set("perms", perms)
	}
	return c.Endpoints.Authorize + "?" + params.Encode()
}

// AccessToken exchanges a request token and verifier for an access token.
func (c *Client) AccessToken(ctx context.Context, requestToken, requestTokenSecret, verifier string) (*AccessTokenResponse, error) {
	tempClient := &Client{
		APIKey:      c.APIKey,
		APISecret:   c.APISecret,
		OAuthToken:  requestToken,
		OAuthSecret: requestTokenSecret,
		HTTP:        c.HTTP,
		UserAgent:   c.UserAgent,
		Endpoints:   c.Endpoints,
	}

	form := url.Values{
		"oauth_verifier": {verifier},
	}
	values, err := tempClient.postOAuthForm(ctx, c.Endpoints.AccessToken, form, form, "access token")
	if err != nil {
		return nil, err
	}

	return &AccessTokenResponse{
		Token:       values.Get("oauth_token"),
		TokenSecret: values.Get("oauth_token_secret"),
		UserNSID:    values.Get("user_nsid"),
		Username:    values.Get("username"),
		FullName:    values.Get("fullname"),
	}, nil
}
