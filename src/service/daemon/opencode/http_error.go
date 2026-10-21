package opencode

import "fmt"

type HTTPError struct {
	Status  int
	Tag     string
	Message string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("OpenCode HTTP %d: %s", e.Status, e.Message) }
