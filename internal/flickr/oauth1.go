package flickr

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"strconv"
	"strings"
	"time"
)

// OAuthCredentials holds OAuth 1.0a consumer and token credentials.
type OAuthCredentials struct {
	ConsumerKey    string
	ConsumerSecret string
	Token          string
	TokenSecret    string
}

// OAuthSigner signs requests using OAuth 1.0a HMAC-SHA1.
type OAuthSigner struct {
	Creds OAuthCredentials
	Now   func() time.Time
	Nonce func() string
}

// NewOAuthSigner creates a signer with default time and nonce functions.
func NewOAuthSigner(creds OAuthCredentials) OAuthSigner {
	return OAuthSigner{
		Creds: creds,
		Now:   time.Now,
		Nonce: func() string {
			return fmt.Sprintf("%016x", rand.Int63())
		},
	}
}

const hexUpper = "0123456789ABCDEF"

var unreservedByte = func() (table [256]bool) {
	const unreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"
	for i := 0; i < len(unreserved); i++ {
		table[unreserved[i]] = true
	}
	return table
}()

// PercentEncode encodes a string per RFC3986.
// A-Z a-z 0-9 - . _ ~ remain unescaped, space encodes as %20.
func PercentEncode(s string) string {
	encodedLen := len(s)
	for i := 0; i < len(s); i++ {
		if !unreservedByte[s[i]] {
			encodedLen += 2
		}
	}
	if encodedLen == len(s) {
		return s
	}

	var buf strings.Builder
	buf.Grow(encodedLen)
	writePercentEncoded(&buf, s)
	return buf.String()
}

// NormalizeParams normalizes parameters per OAuth spec.
// Parameters are sorted by encoded key, then by encoded value.
func NormalizeParams(params map[string][]string) string {
	type kv struct{ k, v string }
	count := 0
	for _, vs := range params {
		count += len(vs)
	}
	pairs := make([]kv, 0, count)
	encodedLen := 0
	for k, vs := range params {
		ek := PercentEncode(k)
		for _, v := range vs {
			ev := PercentEncode(v)
			pairs = append(pairs, kv{ek, ev})
			encodedLen += len(ek) + len(ev)
		}
	}
	slices.SortFunc(pairs, func(a, b kv) int {
		if c := cmp.Compare(a.k, b.k); c != 0 {
			return c
		}
		return cmp.Compare(a.v, b.v)
	})

	var buf strings.Builder
	if len(pairs) > 0 {
		buf.Grow(encodedLen + 2*len(pairs) - 1)
	}
	for i, p := range pairs {
		if i > 0 {
			buf.WriteByte('&')
		}
		buf.WriteString(p.k)
		buf.WriteByte('=')
		buf.WriteString(p.v)
	}
	return buf.String()
}

// SignatureBaseString constructs the signature base string.
func SignatureBaseString(method, baseURL string, params map[string][]string) string {
	return strings.ToUpper(method) + "&" + PercentEncode(baseURL) + "&" + PercentEncode(NormalizeParams(params))
}

// SigningKey constructs the signing key.
func SigningKey(consumerSecret, tokenSecret string) string {
	return PercentEncode(consumerSecret) + "&" + PercentEncode(tokenSecret)
}

// HMACSHA1Signature computes the HMAC-SHA1 signature.
func HMACSHA1Signature(baseString, signingKey string) string {
	mac := hmac.New(sha1.New, []byte(signingKey))
	mac.Write([]byte(baseString))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// OAuthParams returns the standard OAuth parameters.
func (s *OAuthSigner) OAuthParams() map[string]string {
	return map[string]string{
		"oauth_consumer_key":     s.Creds.ConsumerKey,
		"oauth_nonce":            s.Nonce(),
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        strconv.FormatInt(s.Now().Unix(), 10),
		"oauth_version":          "1.0",
	}
}

// Sign signs a request and returns the OAuth parameters including signature.
// The returned map includes all OAuth protocol parameters (consumer_key, nonce,
// timestamp, signature, etc.) plus any params that start with "oauth_" from the
// input params (e.g. oauth_callback, oauth_verifier).
func (s *OAuthSigner) Sign(method, baseURL string, params map[string][]string) (map[string]string, error) {
	oauthParams := s.OAuthParams()

	if s.Creds.Token != "" {
		oauthParams["oauth_token"] = s.Creds.Token
	}

	for k, vs := range params {
		if len(vs) > 0 && len(k) > 6 && k[:6] == "oauth_" {
			oauthParams[k] = vs[0]
		}
	}

	sigParams := make(map[string][]string, len(params)+len(oauthParams))
	maps.Copy(sigParams, params)
	for k, v := range oauthParams {
		if k == "oauth_signature" {
			continue
		}
		sigParams[k] = []string{v}
	}

	baseString := SignatureBaseString(method, baseURL, sigParams)
	signingKey := SigningKey(s.Creds.ConsumerSecret, s.Creds.TokenSecret)
	oauthParams["oauth_signature"] = HMACSHA1Signature(baseString, signingKey)

	return oauthParams, nil
}

func percentEncodedLen(s string) int {
	n := len(s)
	for i := 0; i < len(s); i++ {
		if !unreservedByte[s[i]] {
			n += 2
		}
	}
	return n
}

func writePercentEncoded(buf *strings.Builder, s string) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if unreservedByte[c] {
			buf.WriteByte(c)
		} else {
			buf.WriteByte('%')
			buf.WriteByte(hexUpper[c>>4])
			buf.WriteByte(hexUpper[c&0x0f])
		}
	}
}

// AuthorizationHeader formats OAuth parameters as an Authorization header value.
func AuthorizationHeader(oauthParams map[string]string) string {
	keys := make([]string, 0, len(oauthParams))
	headerLen := len("OAuth ")
	for k, v := range oauthParams {
		keys = append(keys, k)
		headerLen += percentEncodedLen(k) + percentEncodedLen(v) + 3
	}
	if len(keys) > 0 {
		headerLen += 2 * (len(keys) - 1)
	}
	slices.Sort(keys)

	var buf strings.Builder
	buf.Grow(headerLen)
	buf.WriteString("OAuth ")
	for i, k := range keys {
		if i > 0 {
			buf.WriteString(", ")
		}
		writePercentEncoded(&buf, k)
		buf.WriteString("=\"")
		writePercentEncoded(&buf, oauthParams[k])
		buf.WriteByte('"')
	}
	return buf.String()
}
