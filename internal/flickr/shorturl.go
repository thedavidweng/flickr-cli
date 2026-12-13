package flickr

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// base58Alphabet is Flickr's short-URL alphabet; it excludes 0, I, O, and l.
const base58Alphabet = "123456789abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"

var base58Index = func() (table [128]int8) {
	for i := range table {
		table[i] = -1
	}
	for i := 0; i < len(base58Alphabet); i++ {
		table[base58Alphabet[i]] = int8(i)
	}
	return table
}()

func base58Decode(s string) (uint64, error) {
	var result uint64
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 128 || base58Index[c] < 0 {
			return 0, fmt.Errorf("invalid base58 character: %c", c)
		}
		result = result*58 + uint64(base58Index[c])
	}
	return result, nil
}

func DecodeShortURL(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	host := strings.ToLower(u.Host)
	if host != "flic.kr" && host != "flickr.com" && host != "www.flickr.com" {
		return "", fmt.Errorf("not a Flickr short URL: %s", rawURL)
	}

	p := strings.TrimPrefix(u.Path, "/")
	parts := strings.SplitN(p, "/", 3)
	if len(parts) < 2 || parts[0] != "p" || parts[1] == "" {
		return "", fmt.Errorf("not a photo short URL: %s", rawURL)
	}

	id, err := base58Decode(parts[1])
	if err != nil {
		return "", fmt.Errorf("decoding short URL ID: %w", err)
	}

	return strconv.FormatUint(id, 10), nil
}

// ResolvePhotoID accepts a bare numeric ID, a full Flickr URL, or a short URL.
func ResolvePhotoID(input string) (string, error) {
	s := strings.TrimSpace(input)

	if _, err := strconv.ParseUint(s, 10, 64); err == nil && !strings.Contains(s, "/") {
		return s, nil
	}

	if strings.Contains(s, "flic.kr") {
		return DecodeShortURL(s)
	}

	if strings.Contains(s, "flickr.com") {
		u, err := url.Parse(s)
		if err != nil {
			return "", fmt.Errorf("invalid URL: %w", err)
		}
		parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
		if len(parts) >= 3 && parts[0] == "photos" {
			id := parts[2]
			if _, err := strconv.ParseUint(id, 10, 64); err == nil {
				return id, nil
			}
		}
		return "", fmt.Errorf("cannot extract photo ID from URL: %s", s)
	}

	return "", fmt.Errorf("unrecognized photo identifier: %s", s)
}
