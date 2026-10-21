package opencode

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAttachmentDataValidation(t *testing.T) {
	for _, file := range []Attachment{
		{Content: "https://example.com/file"},
		{Content: "data:text/html,<script>bad</script>"},
		{Content: "data:image/svg+xml;base64,PHN2Zz4="},
		{Content: "data:text/plain;base64,not-base64"},
		{Content: "data:text/plain;base64,aGVsbG8=", Mime: "image/png"},
		{Content: "data:text/plain;base64,aGVsbG8=", Path: "file.ts"},
		{Content: "data:text/plain;base64,AA=="},
	} {
		raw, _ := json.Marshal([]Attachment{file})
		if _, err := promptAttachments(t.TempDir(), map[string]string{AttachmentsEnv: string(raw)}); err == nil {
			t.Errorf("accepted invalid attachment %#v", file)
		}
	}
	files := []Attachment{{Content: "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("a", 600000)))}, {Content: "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("b", 600000)))}}
	raw, _ := json.Marshal(files)
	if _, err := promptAttachments(t.TempDir(), map[string]string{AttachmentsEnv: string(raw)}); err == nil {
		t.Error("accepted oversized total attachment bytes")
	}
}

func TestAttachmentSourceIsImmutableBoundedAndPrivatePathsBlocked(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source.ts"), []byte("export const value = 1;"), 0600); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal([]Attachment{{Path: "source.ts"}})
	files, err := promptAttachments(dir, map[string]string{AttachmentsEnv: string(raw)})
	if err != nil {
		t.Fatal(err)
	}
	if files[0].Path != "" || !strings.HasPrefix(files[0].Content, "data:text/plain;base64,") {
		t.Fatal("source path was forwarded instead of bounded bytes")
	}
	for _, name := range []string{"../outside", ".env", ".env.local", "dir/.opencode/auth.json", "dir/service-account.json", "credentials.json", "private_key.json", ".shipyard/secrets.env", "node_modules/foo.js", "id_ed25519", "secret.pfx", "app/../.env", "app/file\n.ts", "C:/outside"} {
		if attachmentPathAllowed(name) {
			t.Errorf("unsafe context path accepted: %q", name)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "binary.ts"), []byte{0xff, 0, 1}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readAttachmentSource(dir, "binary.ts"); err == nil {
		t.Error("binary context accepted")
	}
	if err := os.Symlink(filepath.Join(dir, "source.ts"), filepath.Join(dir, "alias.ts")); err == nil {
		if _, err := readAttachmentSource(dir, "alias.ts"); err == nil {
			t.Error("source symlink accepted")
		}
	}
}

func TestEventRedactionProtectsCustomCredentialNames(t *testing.T) {
	projector := newEventProjector("s", map[string]string{"AWS_ACCESS_KEY_ID": "access-key-example", "CUSTOM_APIKEY": "custom-key-example", "DATABASE_URL": "postgres://secret-db"})
	result := projector.redact(map[string]any{"text": "access-key-example custom-key-example postgres://secret-db", "clientSecret": "private", "tokens": map[string]any{"input": 123}}).(map[string]any)
	if strings.Contains(result["text"].(string), "example") || strings.Contains(result["text"].(string), "secret-db") {
		t.Fatal("credential text leaked")
	}
	if _, ok := result["clientSecret"]; ok {
		t.Fatal("credential field leaked")
	}
	if result["tokens"] == nil {
		t.Fatal("usage metadata was removed")
	}
}
