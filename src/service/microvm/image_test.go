package microvm

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAWSCreateGetDeleteImage(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /"+APIVersion+"/microvm-images", func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var body createImageBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if body.CodeArtifact == nil || body.CodeArtifact.URI == "" || body.BaseImageArn == "" || body.BuildRoleArn == "" {
			http.Error(w, "missing fields", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(imageAPIResponse{
			ImageArn: "arn:aws:lambda:us-east-1:1:microvm-image:shipyard",
			Name:     body.Name,
			State:    "CREATING",
		})
	})
	mux.HandleFunc("GET /"+APIVersion+"/microvm-images/shipyard", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(imageAPIResponse{
			ImageArn: "arn:aws:lambda:us-east-1:1:microvm-image:shipyard",
			Name:     "shipyard",
			State:    "CREATED",
		})
	})
	mux.HandleFunc("DELETE /"+APIVersion+"/microvm-images/shipyard", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cli, err := NewAWS(AWSConfig{BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatalf("NewAWS: %v", err)
	}
	img, err := cli.CreateImage(t.Context(), CreateImageRequest{
		Name:            "shipyard",
		BaseImageArn:    "arn:aws:lambda:us-east-1:aws:microvm-image:managed",
		BuildRoleArn:    "arn:aws:iam::1:role/build",
		CodeArtifactURI: "s3://bucket/image.zip",
	})
	if err != nil {
		t.Fatalf("CreateImage: %v", err)
	}
	if img.State != "CREATING" {
		t.Fatalf("state = %s", img.State)
	}
	got, err := cli.GetImage(t.Context(), "shipyard")
	if err != nil {
		t.Fatalf("GetImage: %v", err)
	}
	if got.State != "CREATED" {
		t.Fatalf("GetImage state = %s", got.State)
	}
	if err := cli.DeleteImage(t.Context(), "shipyard"); err != nil {
		t.Fatalf("DeleteImage: %v", err)
	}
}
