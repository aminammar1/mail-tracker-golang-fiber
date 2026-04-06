package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadBodyFromFile(t *testing.T) {
	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "message.txt")
	content := "Hello from file\nThis is a longer plain text body."

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	loaded, err := loadBodyFromFile(path)
	if err != nil {
		t.Fatalf("loadBodyFromFile returned error: %v", err)
	}
	if loaded != content {
		t.Fatalf("expected %q, got %q", content, loaded)
	}
}

func TestLoadBodyFromQuotedFilePath(t *testing.T) {
	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "message.txt")
	content := "Hello from quoted file path."

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	loaded, err := loadBodyFromFile(`"` + path + `"`)
	if err != nil {
		t.Fatalf("loadBodyFromFile returned error: %v", err)
	}
	if loaded != content {
		t.Fatalf("expected %q, got %q", content, loaded)
	}
}

func TestFormatExactTime(t *testing.T) {
	originalLocal := time.Local
	time.Local = time.FixedZone("CEST", 2*60*60)
	defer func() {
		time.Local = originalLocal
	}()

	value := time.Date(2026, 4, 6, 20, 13, 24, 0, time.UTC)
	formatted := formatExactTime(value)

	if !strings.Contains(formatted, "2026-04-06 22:13:24 CEST") {
		t.Fatalf("unexpected local output: %q", formatted)
	}
	if !strings.Contains(formatted, "20:13:24 UTC") {
		t.Fatalf("unexpected utc output: %q", formatted)
	}
}

func TestBuildBodyFilePreview(t *testing.T) {
	body := "line1\nline2\nline3\nline4\nline5\nline6\nline7\nline8\nline9"

	preview := buildBodyFilePreview(`"C:\temp\mail.txt"`, body)

	if preview.Path != `C:\temp\mail.txt` {
		t.Fatalf("unexpected path: %q", preview.Path)
	}
	if preview.Lines != 9 {
		t.Fatalf("unexpected lines count: %d", preview.Lines)
	}
	if !strings.Contains(preview.Preview, "line8") {
		t.Fatalf("expected preview to include line8, got %q", preview.Preview)
	}
	if !strings.HasSuffix(preview.Preview, "...") {
		t.Fatalf("expected preview truncation marker, got %q", preview.Preview)
	}
}
