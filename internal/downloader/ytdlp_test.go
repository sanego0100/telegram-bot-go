package downloader

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func withMockLookPath(t *testing.T, fn func(string) (string, error)) {
	t.Helper()
	orig := lookPath
	lookPath = fn
	t.Cleanup(func() {
		lookPath = orig
	})
}

func TestNewChecksDependencies(t *testing.T) {
	tests := []struct {
		name        string
		available   map[string]bool
		wantErr     bool
		wantContain []string
	}{
		{
			name:      "all present",
			available: map[string]bool{"yt-dlp": true, "ffmpeg": true},
			wantErr:   false,
		},
		{
			name:        "missing yt-dlp",
			available:   map[string]bool{"ffmpeg": true},
			wantErr:     true,
			wantContain: []string{"yt-dlp"},
		},
		{
			name:        "missing ffmpeg",
			available:   map[string]bool{"yt-dlp": true},
			wantErr:     true,
			wantContain: []string{"ffmpeg"},
		},
		{
			name:        "missing both",
			available:   map[string]bool{},
			wantErr:     true,
			wantContain: []string{"yt-dlp", "ffmpeg"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			withMockLookPath(t, func(file string) (string, error) {
				if tc.available[file] {
					return "/usr/bin/" + file, nil
				}
				return "", errors.New("not found")
			})

			dlDir := filepath.Join(t.TempDir(), "downloads")
			dl, err := New(dlDir, 50)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("New() expected error, got nil")
				}
				for _, sub := range tc.wantContain {
					if !strings.Contains(err.Error(), sub) {
						t.Errorf("error %q does not mention %q", err.Error(), sub)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			if dl.DownloadDir != dlDir {
				t.Errorf("DownloadDir = %q, want %q", dl.DownloadDir, dlDir)
			}
			if _, statErr := os.Stat(dlDir); statErr != nil {
				t.Errorf("download dir was not created: %v", statErr)
			}
		})
	}
}

func TestCleanupStale(t *testing.T) {
	withMockLookPath(t, func(file string) (string, error) {
		return "/usr/bin/" + file, nil
	})

	dir := t.TempDir()
	dl, err := New(dir, 50)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}

	staleDir := filepath.Join(dir, "job_12345")
	keepDir := filepath.Join(dir, "other_dir")
	keepFile := filepath.Join(dir, "job_file.txt")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(keepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keepFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := dl.CleanupStale(); err != nil {
		t.Fatalf("CleanupStale() error: %v", err)
	}

	if _, err := os.Stat(staleDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected stale dir to be removed, stat err = %v", err)
	}
	if _, err := os.Stat(keepDir); err != nil {
		t.Errorf("expected non-job dir to remain, stat err = %v", err)
	}
	if _, err := os.Stat(keepFile); err != nil {
		t.Errorf("expected file to remain, stat err = %v", err)
	}
}

func TestValidateURL(t *testing.T) {
	valid := []string{
		"https://youtube.com/watch?v=dQw4w9WgXcQ",
		"http://example.com/video.mp4",
	}
	for _, u := range valid {
		if err := validateURL(u); err != nil {
			t.Errorf("validateURL(%q) = %v, want nil", u, err)
		}
	}

	invalid := []string{
		"",
		"ftp://example.com/file",
		"https://",
		"not a url",
		"/local/path",
	}
	for _, u := range invalid {
		if err := validateURL(u); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("validateURL(%q) = %v, want ErrInvalidURL", u, err)
		}
	}
}

func TestClassifyError(t *testing.T) {
	baseErr := errors.New("exit status 1")

	ctxTimeout, cancelTimeout := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelTimeout()
	if err := classifyError(ctxTimeout, baseErr, ""); !errors.Is(err, ErrDownloadTimeout) {
		t.Errorf("timeout error = %v, want ErrDownloadTimeout", err)
	}

	ctxCanceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := classifyError(ctxCanceled, baseErr, ""); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled error = %v, want context.Canceled", err)
	}

	cases := []struct {
		output string
		want   error
	}{
		{"error: file is larger than max-filesize", ErrFileTooLarge},
		{"error: unsupported url: https://example.com", ErrInvalidURL},
		{"error: private video. sign in if you've been granted access", ErrUnavailable},
		{"error: http error 404: not found", ErrUnavailable},
	}
	for _, tc := range cases {
		if err := classifyError(context.Background(), baseErr, tc.output); !errors.Is(err, tc.want) {
			t.Errorf("classifyError(%q) = %v, want %v", tc.output, err, tc.want)
		}
	}
}

func TestExtractFilePathAndHelpers(t *testing.T) {
	stdout := "[info] Downloading...\n/tmp/downloads/job_1/video.mp4\n"
	if got := extractFilePath(stdout); got != "/tmp/downloads/job_1/video.mp4" {
		t.Errorf("extractFilePath() = %q, want /tmp/downloads/job_1/video.mp4", got)
	}
	if got := extractFilePath("relative/path.mp4\n"); got != "" {
		t.Errorf("extractFilePath(relative) = %q, want empty", got)
	}
	if got := firstNonEmpty("", "  ", "artist", "uploader"); got != "artist" {
		t.Errorf("firstNonEmpty() = %q, want artist", got)
	}
	if msg := UserFriendlyError(ErrFileTooLarge, 50); !strings.Contains(msg, "50") {
		t.Errorf("UserFriendlyError(ErrFileTooLarge, 50) = %q, expected limit 50", msg)
	}
}
