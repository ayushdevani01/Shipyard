package microvm

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// ImageClient creates and inspects MicroVM images (create-microvm-image path).
// Implemented by *AWS alongside the runtime Client.
type ImageClient interface {
	CreateImage(ctx context.Context, req CreateImageRequest) (*Image, error)
	GetImage(ctx context.Context, imageIdentifier string) (*Image, error)
	DeleteImage(ctx context.Context, imageIdentifier string) error
}

// CreateImageRequest maps CreateMicrovmImage (API 2025-09-09).
type CreateImageRequest struct {
	Name          string
	Description   string
	BaseImageArn  string
	BuildRoleArn  string
	CodeArtifactURI string // S3 URI of Dockerfile ZIP (spec / §9.22)
	ClientToken   string
	HooksPort     int // application hook listen port (e.g. 9100)
}

// Image is a portable view of a MicroVM image resource.
type Image struct {
	ImageArn    string
	Name        string
	State       string
	Description string
}

type createImageBody struct {
	Name         string            `json:"name"`
	Description  string            `json:"description,omitempty"`
	BaseImageArn string            `json:"baseImageArn"`
	BuildRoleArn string            `json:"buildRoleArn"`
	ClientToken  string            `json:"clientToken,omitempty"`
	CodeArtifact *codeArtifactBody `json:"codeArtifact"`
	Hooks        *hooksBody        `json:"hooks,omitempty"`
}

type codeArtifactBody struct {
	URI string `json:"uri"`
}

type hooksBody struct {
	Port              int                    `json:"port"`
	MicrovmHooks      map[string]any         `json:"microvmHooks,omitempty"`
	MicrovmImageHooks map[string]any         `json:"microvmImageHooks,omitempty"`
}

type imageAPIResponse struct {
	ImageArn    string `json:"imageArn"`
	Name        string `json:"name"`
	State       string `json:"state"`
	Description string `json:"description"`
}

// CreateImage calls CreateMicrovmImage: POST /2025-09-09/microvm-images.
func (a *AWS) CreateImage(ctx context.Context, req CreateImageRequest) (*Image, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, fmt.Errorf("%w: name is required", ErrInvalidArgument)
	}
	if strings.TrimSpace(req.BaseImageArn) == "" {
		return nil, fmt.Errorf("%w: baseImageArn is required", ErrInvalidArgument)
	}
	if strings.TrimSpace(req.BuildRoleArn) == "" {
		return nil, fmt.Errorf("%w: buildRoleArn is required", ErrInvalidArgument)
	}
	if strings.TrimSpace(req.CodeArtifactURI) == "" {
		return nil, fmt.Errorf("%w: codeArtifact URI is required", ErrInvalidArgument)
	}
	body := createImageBody{
		Name:         req.Name,
		Description:  req.Description,
		BaseImageArn: req.BaseImageArn,
		BuildRoleArn: req.BuildRoleArn,
		ClientToken:  req.ClientToken,
		CodeArtifact: &codeArtifactBody{URI: req.CodeArtifactURI},
	}
	port := req.HooksPort
	if port == 0 {
		port = 9100
	}
	body.Hooks = &hooksBody{
		Port: port,
		MicrovmHooks: map[string]any{
			"run": "ENABLED", "runTimeoutInSeconds": 30,
			"resume": "ENABLED", "resumeTimeoutInSeconds": 30,
			"suspend": "ENABLED", "suspendTimeoutInSeconds": 30,
			"terminate": "ENABLED", "terminateTimeoutInSeconds": 30,
		},
		MicrovmImageHooks: map[string]any{
			"ready": "ENABLED", "readyTimeoutInSeconds": 60,
			"validate": "ENABLED", "validateTimeoutInSeconds": 30,
		},
	}
	var out imageAPIResponse
	if err := a.doJSON(ctx, http.MethodPost, "/"+APIVersion+"/microvm-images", body, &out); err != nil {
		return nil, err
	}
	return &Image{ImageArn: out.ImageArn, Name: out.Name, State: out.State, Description: out.Description}, nil
}

// GetImage calls GetMicrovmImage: GET /2025-09-09/microvm-images/{id}.
func (a *AWS) GetImage(ctx context.Context, imageIdentifier string) (*Image, error) {
	id := strings.TrimSpace(imageIdentifier)
	if id == "" {
		return nil, fmt.Errorf("%w: imageIdentifier is required", ErrInvalidArgument)
	}
	var out imageAPIResponse
	path := "/" + APIVersion + "/microvm-images/" + url.PathEscape(id)
	if err := a.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &Image{ImageArn: out.ImageArn, Name: out.Name, State: out.State, Description: out.Description}, nil
}

// DeleteImage calls DeleteMicrovmImage: DELETE /2025-09-09/microvm-images/{id}.
func (a *AWS) DeleteImage(ctx context.Context, imageIdentifier string) error {
	id := strings.TrimSpace(imageIdentifier)
	if id == "" {
		return fmt.Errorf("%w: imageIdentifier is required", ErrInvalidArgument)
	}
	path := "/" + APIVersion + "/microvm-images/" + url.PathEscape(id)
	return a.doJSON(ctx, http.MethodDelete, path, nil, nil)
}

var _ ImageClient = (*AWS)(nil)
