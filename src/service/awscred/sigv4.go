// Package awscred provides AWS static credentials and SigV4 request signing
// without depending on the AWS SDK (so no network fetch is required to build).
package awscred

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// Credentials holds long-lived or temporary AWS credentials from the environment.
type Credentials struct {
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
}

// FromEnv loads AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, and optional
// AWS_SESSION_TOKEN. Returns ok=false when access key or secret is missing.
func FromEnv() (Credentials, bool) {
	c := Credentials{
		AccessKeyID:     strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		SecretAccessKey: strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		SessionToken:    strings.TrimSpace(os.Getenv("AWS_SESSION_TOKEN")),
	}
	if c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return Credentials{}, false
	}
	return c, true
}

// RegionFromEnv returns AWS_REGION or AWS_DEFAULT_REGION or "us-east-1".
func RegionFromEnv() string {
	if r := strings.TrimSpace(os.Getenv("AWS_REGION")); r != "" {
		return r
	}
	if r := strings.TrimSpace(os.Getenv("AWS_DEFAULT_REGION")); r != "" {
		return r
	}
	return "us-east-1"
}

// SigV4 signs HTTP requests for an AWS service using Signature Version 4.
type SigV4 struct {
	Credentials Credentials
	Region      string
	Service     string
	// Now is optional; tests inject a fixed clock. Defaults to time.Now().UTC.
	Now func() time.Time
}

// Sign mutates req with Authorization (and X-Amz-Date / security-token) headers.
// body is the exact payload that will be sent (may be nil/empty).
func (s *SigV4) Sign(req *http.Request, body []byte) error {
	if s == nil {
		return fmt.Errorf("awscred: nil signer")
	}
	if s.Credentials.AccessKeyID == "" || s.Credentials.SecretAccessKey == "" {
		return fmt.Errorf("awscred: missing credentials")
	}
	region := strings.TrimSpace(s.Region)
	if region == "" {
		region = "us-east-1"
	}
	service := strings.TrimSpace(s.Service)
	if service == "" {
		return fmt.Errorf("awscred: service is required")
	}
	nowFn := s.Now
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	t := nowFn().UTC()
	amzDate := t.Format("20060102T150405Z")
	dateStamp := t.Format("20060102")

	payloadHash := hashHex(body)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if s.Credentials.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", s.Credentials.SessionToken)
	}
	if req.Header.Get("Host") == "" {
		req.Header.Set("Host", req.URL.Host)
	}

	signedHeaders, canonicalHeaders := canonicalHeaderBlock(req.Header)
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI(req.URL),
		canonicalQuery(req.URL),
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := strings.Join([]string{dateStamp, region, service, "aws4_request"}, "/")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		hashHex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigningKey(s.Credentials.SecretAccessKey, dateStamp, region, service)
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	auth := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.Credentials.AccessKeyID, credentialScope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", auth)
	return nil
}

func hashHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key, data []byte) []byte {
	m := hmac.New(sha256.New, key)
	_, _ = m.Write(data)
	return m.Sum(nil)
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func canonicalURI(u *url.URL) string {
	if u == nil || u.EscapedPath() == "" {
		return "/"
	}
	p := u.EscapedPath()
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

func canonicalQuery(u *url.URL) string {
	if u == nil || u.RawQuery == "" {
		return ""
	}
	values := u.Query()
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := values[k]
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}
	return strings.Join(parts, "&")
}

func canonicalHeaderBlock(h http.Header) (signedHeaders, canonical string) {
	type kv struct{ k, v string }
	var items []kv
	for k, vals := range h {
		lk := strings.ToLower(k)
		if lk == "authorization" {
			continue
		}
		// Join multi-value headers with commas per SigV4 rules.
		trimmed := make([]string, 0, len(vals))
		for _, v := range vals {
			trimmed = append(trimmed, strings.Join(strings.Fields(v), " "))
		}
		items = append(items, kv{lk, strings.Join(trimmed, ",")})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].k < items[j].k })
	var b strings.Builder
	names := make([]string, 0, len(items))
	for _, it := range items {
		names = append(names, it.k)
		b.WriteString(it.k)
		b.WriteByte(':')
		b.WriteString(it.v)
		b.WriteByte('\n')
	}
	return strings.Join(names, ";"), b.String()
}
