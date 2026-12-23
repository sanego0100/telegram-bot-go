package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	BotToken               string
	BotUsername            string
	DownloadDir            string
	MaxFileSizeMB          int64
	MaxConcurrentDownloads int
	AllowedChatIDs         map[int64]struct{}
}

func (c *Config) IsChatAllowed(chatID int64) bool {
	if len(c.AllowedChatIDs) == 0 {
		return true
	}
	_, ok := c.AllowedChatIDs[chatID]
	return ok
}

func Load() (*Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return nil, fmt.Errorf("failed to parse .env: %w", err)
	}

	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if token == "" {
		return nil, fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}

	username := strings.TrimPrefix(strings.TrimSpace(os.Getenv("BOT_USERNAME")), "@")
	if username == "" {
		return nil, fmt.Errorf("BOT_USERNAME is required")
	}

	downloadDir := strings.TrimSpace(os.Getenv("DOWNLOAD_DIR"))
	if downloadDir == "" {
		downloadDir = "/tmp/downloads"
	}

	maxSize := parsePositiveInt64(os.Getenv("MAX_FILE_SIZE_MB"), 50)
	maxConcurrent := int(parsePositiveInt64(os.Getenv("MAX_CONCURRENT_DOWNLOADS"), 3))

	allowedChats, err := parseChatIDs(os.Getenv("ALLOWED_CHAT_IDS"))
	if err != nil {
		return nil, fmt.Errorf("invalid ALLOWED_CHAT_IDS: %w", err)
	}

	return &Config{
		BotToken:               token,
		BotUsername:            username,
		DownloadDir:            downloadDir,
		MaxFileSizeMB:          maxSize,
		MaxConcurrentDownloads: maxConcurrent,
		AllowedChatIDs:         allowedChats,
	}, nil
}

func parsePositiveInt64(raw string, fallback int64) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func parseChatIDs(raw string) (map[int64]struct{}, error) {
	result := make(map[int64]struct{})
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return result, nil
	}

	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("cannot parse %q as chat ID: %w", part, err)
		}
		result[id] = struct{}{}
	}
	return result, nil
}

// loadDotEnv читает KEY=VALUE из .env без перезаписи уже заданных переменных окружения.
// Поддерживает парные кавычки и inline-комментарии вне кавычек.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		line = strings.TrimPrefix(line, "export ")
		key, rawVal, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}

		val := parseEnvValue(strings.TrimSpace(rawVal))
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}

	return scanner.Err()
}

func parseEnvValue(raw string) string {
	if len(raw) == 0 {
		return ""
	}

	if quote := raw[0]; quote == '"' || quote == '\'' {
		for i := 1; i < len(raw); i++ {
			if raw[i] == quote && raw[i-1] != '\\' {
				val := raw[1:i]
				if quote == '"' {
					val = strings.ReplaceAll(val, `\"`, `"`)
				}
				return val
			}
		}
		return raw
	}

	if idx := strings.IndexByte(raw, '#'); idx != -1 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw)
}