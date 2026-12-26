package config

import (
	"os"
	"path/filepath"
	"testing"
)

func clearConfigEnv(t *testing.T) {
	t.Helper()
	keys := []string{
		"TELEGRAM_BOT_TOKEN",
		"BOT_USERNAME",
		"DOWNLOAD_DIR",
		"MAX_FILE_SIZE_MB",
		"MAX_CONCURRENT_DOWNLOADS",
		"ALLOWED_CHAT_IDS",
	}
	for _, k := range keys {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}
}

func TestLoadOptionalBotUsernameAndDefaults(t *testing.T) {
	t.Chdir(t.TempDir())
	clearConfigEnv(t)
	t.Setenv("TELEGRAM_BOT_TOKEN", "123:ABC")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.BotToken != "123:ABC" {
		t.Errorf("BotToken = %q, want %q", cfg.BotToken, "123:ABC")
	}
	if cfg.BotUsername != "" {
		t.Errorf("BotUsername = %q, want empty", cfg.BotUsername)
	}
	if cfg.DownloadDir != "/tmp/downloads" {
		t.Errorf("DownloadDir = %q, want %q", cfg.DownloadDir, "/tmp/downloads")
	}
	if cfg.MaxFileSizeMB != 50 {
		t.Errorf("MaxFileSizeMB = %d, want 50", cfg.MaxFileSizeMB)
	}
	if cfg.MaxConcurrentDownloads != 3 {
		t.Errorf("MaxConcurrentDownloads = %d, want 3", cfg.MaxConcurrentDownloads)
	}
	if !cfg.IsChatAllowed(12345) {
		t.Errorf("IsChatAllowed(12345) = false, want true when allowlist is empty")
	}
}

func TestLoadRequiresToken(t *testing.T) {
	t.Chdir(t.TempDir())
	clearConfigEnv(t)

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error when TELEGRAM_BOT_TOKEN is missing")
	}
}

func TestLoadFromDotEnvAndEnvPrecedence(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	clearConfigEnv(t)

	dotEnv := `
# comment
export TELEGRAM_BOT_TOKEN="tok_from_file"
BOT_USERNAME=@my_test_bot # inline comment
DOWNLOAD_DIR='/var/tmp/dl'
MAX_FILE_SIZE_MB=25
MAX_CONCURRENT_DOWNLOADS=5
ALLOWED_CHAT_IDS=100, -200, 300
`
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotEnv), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	// Existing environment variable must not be overwritten by .env
	t.Setenv("MAX_FILE_SIZE_MB", "42")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.BotToken != "tok_from_file" {
		t.Errorf("BotToken = %q, want %q", cfg.BotToken, "tok_from_file")
	}
	if cfg.BotUsername != "my_test_bot" {
		t.Errorf("BotUsername = %q, want %q", cfg.BotUsername, "my_test_bot")
	}
	if cfg.DownloadDir != "/var/tmp/dl" {
		t.Errorf("DownloadDir = %q, want %q", cfg.DownloadDir, "/var/tmp/dl")
	}
	if cfg.MaxFileSizeMB != 42 {
		t.Errorf("MaxFileSizeMB = %d, want 42", cfg.MaxFileSizeMB)
	}
	if cfg.MaxConcurrentDownloads != 5 {
		t.Errorf("MaxConcurrentDownloads = %d, want 5", cfg.MaxConcurrentDownloads)
	}
	if !cfg.IsChatAllowed(100) || !cfg.IsChatAllowed(-200) || cfg.IsChatAllowed(999) {
		t.Errorf("IsChatAllowed unexpected results for allowlist %v", cfg.AllowedChatIDs)
	}
}

func TestLoadInvalidAllowedChatIDs(t *testing.T) {
	t.Chdir(t.TempDir())
	clearConfigEnv(t)
	t.Setenv("TELEGRAM_BOT_TOKEN", "123:ABC")
	t.Setenv("ALLOWED_CHAT_IDS", "123,notanumber")

	if _, err := Load(); err == nil {
		t.Fatal("Load() expected error for invalid ALLOWED_CHAT_IDS")
	}
}
