package secrets

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/ayushdevani01/shipyard/src/service/awscred"
)

// kmsHTTP implements AWSKMSAPI against the KMS JSON 1.1 protocol (Encrypt/Decrypt).
type kmsHTTP struct {
	endpoint string
	region   string
	client   *http.Client
	signer   *awscred.SigV4
}

// NewAWSKMSHTTP builds a real KMS HTTP client (no AWS SDK).
// endpoint empty → https://kms.{region}.amazonaws.com
func NewAWSKMSHTTP(region, endpoint string, creds awscred.Credentials, hc *http.Client) (*kmsHTTP, error) {
	region = strings.TrimSpace(region)
	if region == "" {
		region = awscred.RegionFromEnv()
	}
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		endpoint = "https://kms." + region + ".amazonaws.com"
	}
	if _, err := url.Parse(endpoint); err != nil {
		return nil, fmt.Errorf("secrets: kms endpoint: %w", err)
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	return &kmsHTTP{
		endpoint: strings.TrimRight(endpoint, "/"),
		region:   region,
		client:   hc,
		signer: &awscred.SigV4{
			Credentials: creds,
			Region:      region,
			Service:     "kms",
		},
	}, nil
}

func (k *kmsHTTP) Encrypt(ctx context.Context, keyID string, plaintext []byte) ([]byte, error) {
	body := map[string]any{
		"KeyId":     keyID,
		"Plaintext": base64.StdEncoding.EncodeToString(plaintext),
	}
	var out struct {
		CiphertextBlob string `json:"CiphertextBlob"`
	}
	if err := k.post(ctx, "TrentService.Encrypt", body, &out); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(out.CiphertextBlob)
	if err != nil {
		return nil, fmt.Errorf("secrets: kms ciphertext decode: %w", err)
	}
	return raw, nil
}

func (k *kmsHTTP) Decrypt(ctx context.Context, ciphertext []byte) ([]byte, error) {
	body := map[string]any{
		"CiphertextBlob": base64.StdEncoding.EncodeToString(ciphertext),
	}
	var out struct {
		Plaintext string `json:"Plaintext"`
	}
	if err := k.post(ctx, "TrentService.Decrypt", body, &out); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(out.Plaintext)
	if err != nil {
		return nil, fmt.Errorf("secrets: kms plaintext decode: %w", err)
	}
	return raw, nil
}

func (k *kmsHTTP) post(ctx context.Context, target string, in any, out any) error {
	payload, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.endpoint+"/", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", target)
	if err := k.signer.Sign(req, payload); err != nil {
		return err
	}
	res, err := k.client.Do(req)
	if err != nil {
		return fmt.Errorf("secrets: kms http: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("secrets: kms %s: %s", res.Status, strings.TrimSpace(string(raw)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// NewAwsKMSFromEnv returns a configured AwsKMS when SHIPYARD_AWS_KMS_KEY_ID and
// AWS credentials are present; otherwise an unconfigured stub (local default).
// Does not dial AWS until Wrap/Unwrap is invoked.
func configureAwsKMSFromEnv() *AwsKMS {
	keyID := strings.TrimSpace(os.Getenv("SHIPYARD_AWS_KMS_KEY_ID"))
	if keyID == "" {
		return NewAwsKMS()
	}
	if defaultAWSKMSAPI != nil {
		k, err := NewAwsKMSWithAPI(keyID, defaultAWSKMSAPI)
		if err != nil {
			return NewAwsKMS()
		}
		return k
	}
	creds, ok := awscred.FromEnv()
	if !ok {
		return NewAwsKMS()
	}
	api, err := NewAWSKMSHTTP(awscred.RegionFromEnv(), os.Getenv("SHIPYARD_AWS_KMS_ENDPOINT"), creds, nil)
	if err != nil {
		return NewAwsKMS()
	}
	k, err := NewAwsKMSWithAPI(keyID, api)
	if err != nil {
		return NewAwsKMS()
	}
	return k
}
