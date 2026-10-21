package hooks_test

import (
	"testing"

	"github.com/ayushdevani01/shipyard/src/handler/hooks"
)

func TestParseListenAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want string
	}{
		{"127.0.0.1:9100", "127.0.0.1:9100"},
		{"0.0.0.0:9100", "0.0.0.0:9100"},
		{"http://127.0.0.1:9100", "127.0.0.1:9100"},
		{"https://127.0.0.1:9100", "127.0.0.1:9100"},
		{"http://127.0.0.1:9100/", "127.0.0.1:9100"},
		{"http://127.0.0.1:9100/aws/lambda-microvms/runtime/v1/run", "127.0.0.1:9100"},
		{"  http://127.0.0.1:9100  ", "127.0.0.1:9100"},
		{"", ""},
	}

	for _, tc := range tests {
		if got := hooks.ParseListenAddr(tc.in); got != tc.want {
			t.Errorf("ParseListenAddr(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveListenAddr(t *testing.T) {
	t.Parallel()

	const fallback = "127.0.0.1:9100"

	if got := hooks.ResolveListenAddr("0.0.0.0:9100", "http://ignored:9999", fallback); got != "0.0.0.0:9100" {
		t.Fatalf("listen wins: got %q", got)
	}
	if got := hooks.ResolveListenAddr("", "http://127.0.0.1:9200", fallback); got != "127.0.0.1:9200" {
		t.Fatalf("advertised fallback: got %q", got)
	}
	if got := hooks.ResolveListenAddr("", "", fallback); got != fallback {
		t.Fatalf("default: got %q", got)
	}
}
