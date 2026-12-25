package flickr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCallRawSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","result":"success"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	result, err := client.CallRaw(context.Background(), "flickr.test.echo", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) == 0 {
		t.Error("expected non-empty result")
	}
}

func TestCallRawFailResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"fail","code":1,"message":"Not found"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	_, err := client.CallRaw(context.Background(), "flickr.test.fail", nil)
	if err == nil {
		t.Error("expected error for fail response")
	}
}

func TestCallRawHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("Internal Server Error"))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	_, err := client.CallRaw(context.Background(), "flickr.test.error", nil)
	if err == nil {
		t.Error("expected error for HTTP 500")
	}
}

func TestCallDecodesResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","name":"test"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	var result map[string]string
	err := client.Call(context.Background(), "flickr.test.echo", nil, &result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result["name"] != "test" {
		t.Errorf("expected name=test, got %s", result["name"])
	}
}

func TestCallRawInvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok",`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	if _, err := client.CallRaw(context.Background(), "flickr.test.echo", nil); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestCallInvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok",`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	var result map[string]any
	if err := client.Call(context.Background(), "flickr.test.echo", nil, &result); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestCallFailResponseWhitespace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{ "stat" : "fail", "code" : 112, "message" : "Missing" }`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	var result map[string]any
	err := client.Call(context.Background(), "flickr.test.fail", nil, &result)
	var flickrErr *FlickrError
	if !errors.As(err, &flickrErr) {
		t.Fatalf("expected FlickrError, got %v", err)
	}
	if flickrErr.Code != 112 {
		t.Errorf("expected code 112, got %d", flickrErr.Code)
	}
}

func TestCallRawUnicodeEscapedFailResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"\u0066ail","code":1,"message":"Not found"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	_, err := client.CallRaw(context.Background(), "flickr.test.fail", nil)
	var flickrErr *FlickrError
	if !errors.As(err, &flickrErr) {
		t.Fatalf("expected FlickrError, got %v", err)
	}
}

func TestCallUnicodeEscapedFailResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"\u0066ail","code":1,"message":"Not found"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	var result map[string]any
	err := client.Call(context.Background(), "flickr.test.fail", nil, &result)
	var flickrErr *FlickrError
	if !errors.As(err, &flickrErr) {
		t.Fatalf("expected FlickrError, got %v", err)
	}
}

func TestCallSuccessContainingFailString(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","title":"not a fail state"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	var result map[string]string
	if err := client.Call(context.Background(), "flickr.test.echo", nil, &result); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result["title"] != "not a fail state" {
		t.Errorf("unexpected title %q", result["title"])
	}
}

func TestRESTAddsDefaultParams(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("method") == "" {
			t.Error("missing method param")
		}
		if q.Get("api_key") == "" {
			t.Error("missing api_key param")
		}
		if q.Get("format") != "json" {
			t.Error("missing format=json")
		}
		if q.Get("nojsoncallback") != "1" {
			t.Error("missing nojsoncallback=1")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	_, _ = client.CallRaw(context.Background(), "flickr.test.echo", nil)
}

func TestTestLogin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","user":{"id":"test-user-123","username":{"_content":"testuser"}}}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	result, err := client.TestLogin(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected non-nil result")
	}
	if result.UserNSID != "test-user-123" {
		t.Errorf("expected UserNSID=test-user-123, got %s", result.UserNSID)
	}
	if result.Username != "testuser" {
		t.Errorf("expected Username=testuser, got %s", result.Username)
	}
}

func TestTestEcho(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	err := client.TestEcho(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRetryHTTP503(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("Service Unavailable"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok","result":"recovered"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:    "test-key",
		HTTP:      server.Client(),
		Retries:   3,
		Endpoints: Endpoints{REST: server.URL + "/"},
	}

	var result map[string]any
	err := client.Call(context.Background(), "flickr.test.echo", nil, &result)
	if err != nil {
		t.Fatalf("expected call to succeed after retries, got error: %v", err)
	}

	if attempts.Load() != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts.Load())
	}
}

func TestRESTSignsAuthenticatedCall(t *testing.T) {
	var capturedAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"ok"}`))
	}))
	defer server.Close()

	client := &Client{
		APIKey:      "test-key",
		APISecret:   "test-secret",
		OAuthToken:  "test-token",
		OAuthSecret: "test-token-secret",
		HTTP:        server.Client(),
		Endpoints:   Endpoints{REST: server.URL + "/"},
	}

	err := client.Call(context.Background(), "flickr.test.login", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify Authorization header starts with "OAuth "
	if !strings.HasPrefix(capturedAuth, "OAuth ") {
		t.Errorf("expected Authorization header to start with 'OAuth ', got %q", capturedAuth)
	}

	// Verify oauth_signature is present in the header
	if !strings.Contains(capturedAuth, "oauth_signature") {
		t.Errorf("expected Authorization header to contain 'oauth_signature', got %q", capturedAuth)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func BenchmarkCallLargePage(b *testing.B) {
	const photoCount = 500
	var response struct {
		Stat   string `json:"stat"`
		Photos struct {
			Photo   []PhotoListItem `json:"photo"`
			Page    int             `json:"page"`
			Pages   int             `json:"pages"`
			PerPage int             `json:"perpage"`
			Total   int             `json:"total"`
		} `json:"photos"`
	}
	response.Stat = "ok"
	response.Photos.Page = 1
	response.Photos.Pages = 1
	response.Photos.PerPage = photoCount
	response.Photos.Total = photoCount
	response.Photos.Photo = make([]PhotoListItem, photoCount)
	for i := range response.Photos.Photo {
		response.Photos.Photo[i] = PhotoListItem{
			ID:             "photo-50000000000",
			Title:          "benchmark photo title",
			Owner:          "12345678@N00",
			Tags:           "benchmark performance flickr largepage",
			Description:    "benchmark photo description",
			DateUpload:     "1767225600",
			Views:          "1234",
			Media:          "photo",
			PathAlias:      "benchmarkuser",
			OwnerName:      "benchmarkuser",
			License:        "0",
			DateTaken:      "2026-01-01 12:00:00",
			Latitude:       37.7749,
			Longitude:      -122.4194,
			Accuracy:       "16",
			Privacy:        "public",
			MachineTags:    "benchmark:performance=true",
			OriginalFormat: "jpg",
			HeightO:        3000,
			WidthO:         4000,
			HeightK:        1536,
			WidthK:         2048,
			HeightL:        768,
			WidthL:         1024,
			HeightM:        375,
			WidthM:         500,
			HeightS:        180,
			WidthS:         240,
			URLO:           "https://live.staticflickr.com/65535/50000000000_abcdef1234_o.jpg",
			URLK:           "https://live.staticflickr.com/65535/50000000000_abcdef1234_k.jpg",
			URLL:           "https://live.staticflickr.com/65535/50000000000_abcdef1234_b.jpg",
			URLM:           "https://live.staticflickr.com/65535/50000000000_abcdef1234_c.jpg",
			URLS:           "https://live.staticflickr.com/65535/50000000000_abcdef1234_m.jpg",
			Secret:         "abcdef1234",
			Server:         "65535",
			Farm:           66,
		}
	}
	payload, err := json.Marshal(response)
	if err != nil {
		b.Fatalf("marshaling payload: %v", err)
	}

	client := &Client{
		APIKey: "test-key",
		HTTP: &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				Status:     "200 OK",
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(bytes.NewReader(payload)),
				Request:    req,
			}, nil
		})},
		Endpoints: Endpoints{REST: "https://api.example.test/services/rest/"},
	}

	b.ReportAllocs()
	for b.Loop() {
		var result PhotoSearchResponse
		if err := client.Call(context.Background(), "flickr.photos.search", nil, &result); err != nil {
			b.Fatalf("Call: %v", err)
		}
	}
}
