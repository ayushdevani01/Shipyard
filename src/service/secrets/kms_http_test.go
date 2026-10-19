package secrets_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ayushdevani01/shipyard/src/service/awscred"
	"github.com/ayushdevani01/shipyard/src/service/secrets"
)

func TestAWSKMSHTTPRoundTrip(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		raw, _ := io.ReadAll(r.Body)
		target := r.Header.Get("X-Amz-Target")
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "unsigned", 403)
			return
		}
		switch target {
		case "TrentService.Encrypt":
			var in struct {
				KeyID     string `json:"KeyId"`
				Plaintext string `json:"Plaintext"`
			}
			_ = json.Unmarshal(raw, &in)
			pt, _ := base64.StdEncoding.DecodeString(in.Plaintext)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"CiphertextBlob": base64.StdEncoding.EncodeToString(append([]byte("WRAP:"), pt...)),
			})
		case "TrentService.Decrypt":
			var in struct {
				CiphertextBlob string `json:"CiphertextBlob"`
			}
			_ = json.Unmarshal(raw, &in)
			ct, _ := base64.StdEncoding.DecodeString(in.CiphertextBlob)
			pt := ct
			if len(ct) > 5 && string(ct[:5]) == "WRAP:" {
				pt = ct[5:]
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"Plaintext": base64.StdEncoding.EncodeToString(pt),
			})
		default:
			http.Error(w, "bad target", 400)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	api, err := secrets.NewAWSKMSHTTP("us-east-1", srv.URL, awscred.Credentials{
		AccessKeyID:     "AKIATEST",
		SecretAccessKey: "secret",
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewAWSKMSHTTP: %v", err)
	}
	kms, err := secrets.NewAwsKMSWithAPI("alias/shipyard", api)
	if err != nil {
		t.Fatal(err)
	}
	dek := make([]byte, secrets.AESKeySize)
	for i := range dek {
		dek[i] = byte(i + 1)
	}
	wrapped, err := kms.Wrap(context.Background(), dek)
	if err != nil {
		t.Fatalf("Wrap: %v", err)
	}
	got, err := kms.Unwrap(context.Background(), wrapped)
	if err != nil {
		t.Fatalf("Unwrap: %v", err)
	}
	if string(got) != string(dek) {
		t.Fatal("mismatch")
	}
}
