// Package launchpad implements the opt-in Next.js deployment integration.
package launchpad

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func Canonical(key []byte, audience, timestamp, nonce, method, path string, body []byte) string {
	digest := sha256.Sum256(body)
	payload := strings.Join([]string{"shipyard-launchpad-v1", audience, timestamp, nonce, method, path, hex.EncodeToString(digest[:])}, "\n")
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}
func ValidSignature(key []byte, audience, timestamp, nonce, method, path string, body []byte, signature string, now time.Time) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || len(timestamp) != 10 || len(nonce) != 32 || len(signature) != 64 || strings.ToLower(nonce) != nonce || strings.ToLower(signature) != signature {
		return false
	}
	if _, err := hex.DecodeString(nonce); err != nil {
		return false
	}
	provided, err := hex.DecodeString(signature)
	if err != nil {
		return false
	}
	if delta := now.Unix() - seconds; delta > 120 || delta < -120 {
		return false
	}
	expected, _ := hex.DecodeString(Canonical(key, audience, timestamp, nonce, method, path, body))
	return hmac.Equal(provided, expected)
}
func ParseConfig(origin, secret string) (*url.URL, []byte, error) {
	u, err := url.Parse(origin)
	key, keyErr := hex.DecodeString(secret)
	if err != nil || keyErr != nil || len(key) != 32 || strings.ToLower(secret) != secret || u == nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, nil, fmt.Errorf("invalid LaunchPad URL or integration secret")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return nil, nil, fmt.Errorf("LaunchPad requires HTTPS")
	}
	u.Path = ""
	return u, key, nil
}
func (s *Service) request(ctx context.Context, method, path string, payload, out any) error {
	var body []byte
	var err error
	if payload != nil {
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonceHex := hex.EncodeToString(nonce)
	req, err := http.NewRequestWithContext(ctx, method, s.origin+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Shipyard-Timestamp", timestamp)
	req.Header.Set("X-Shipyard-Nonce", nonceHex)
	req.Header.Set("X-Shipyard-Signature", Canonical(s.key, "launchpad", timestamp, nonceHex, method, path, body))
	response, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("LaunchPad is temporarily unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("LaunchPad request returned HTTP %d", response.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(out)
}
