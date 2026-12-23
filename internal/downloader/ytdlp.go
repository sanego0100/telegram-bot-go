package downloader

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type Mode string

const (
	ModeVideo Mode = "video"
	ModeMP3   Mode = "mp3"
)

type Result struct {
	FilePath  string
	Title     string
	Performer string
	Width     int
	Height    int
	Duration  int
}

type YTDLP struct {
	DownloadDir   string
	MaxFileSizeMB int64
}

func New(downloadDir string, maxFileSizeMB int64) (*YTDLP, error) {
	absDir, err := filepath.Abs(downloadDir)
	if err != nil {
		return nil, fmt.Errorf("resolve download dir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("create download dir: %w", err)
	}
	return &YTDLP{
		DownloadDir:   absDir,
		MaxFileSizeMB: maxFileSizeMB,
	}, nil
}

// CleanupStale удаляет оставшиеся после аварийного завершения временные папки job_*.
func (y *YTDLP) CleanupStale() error {
	entries, err := os.ReadDir(y.DownloadDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "job_") {
			_ = os.RemoveAll(filepath.Join(y.DownloadDir, entry.Name()))
		}
	}
	return nil
}

type probePayload struct {
	Type       string          `json:"_type"`
	Title      string          `json:"title"`
	Uploader   string          `json:"uploader"`
	Artist     string          `json:"artist"`
	Duration   float64         `json:"duration"`
	IsLive     bool            `json:"is_live"`
	LiveStatus string          `json:"live_status"`
	Entries    []probePayload  `json:"entries"`
}

func (y *YTDLP) Download(ctx context.Context, rawURL string, mode Mode) (*Result, func(), error) {
	if err := validateURL(rawURL); err != nil {
		return nil, nil, err
	}

	meta, err := y.probe(ctx, rawURL)
	if err != nil {
		return nil, nil, err
	}

	jobDir, err := os.MkdirTemp(y.DownloadDir, "job_*")
	if err != nil {
		return nil, nil, fmt.Errorf("create temp job dir: %w", err)
	}

	cleanup := func() {
		_ = os.RemoveAll(jobDir)
	}

	outputTemplate := filepath.Join(jobDir, "%(title).80s.%(ext)s")
	maxSizeArg := fmt.Sprintf("%dM", y.MaxFileSizeMB)

	args := []string{
		"--no-playlist",
		"--no-warnings",
		"--no-cache-dir",
		"--no-simulate",
		"--restrict-filenames",
		"--max-filesize", maxSizeArg,
		"--print", "after_move:filepath",
		"-o", outputTemplate,
	}

	switch mode {
	case ModeMP3:
		args = append(args,
			"-x",
			"--audio-format", "mp3",
			"--audio-quality", "0",
		)
	default:
		args = append(args,
			"-S", fmt.Sprintf("filesize:%dM,ext:mp4:m4a", y.MaxFileSizeMB),
			"-f", "bv*[ext=mp4]+ba[ext=m4a]/b[ext=mp4]/bv*+ba/b",
			"--merge-output-format", "mp4",
		)
	}

	args = append(args, "--", rawURL)

	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	combinedOut := strings.ToLower(stdout.String() + "\n" + stderr.String())

	if runErr != nil {
		cleanup()
		return nil, nil, classifyError(ctx, runErr, combinedOut)
	}

	filePath := extractFilePath(stdout.String())
	if filePath == "" {
		cleanup()
		if strings.Contains(combinedOut, "max-filesize") || strings.Contains(combinedOut, "larger than") {
			return nil, nil, ErrFileTooLarge
		}
		return nil, nil, fmt.Errorf("yt-dlp finished without output file: %s", strings.TrimSpace(stderr.String()))
	}

	stat, err := os.Stat(filePath)
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("stat downloaded file: %w", err)
	}

	maxBytes := y.MaxFileSizeMB * 1024 * 1024
	if stat.Size() > maxBytes {
		cleanup()
		return nil, nil, ErrFileTooLarge
	}

	res := &Result{
		FilePath:  filePath,
		Title:     meta.Title,
		Performer: firstNonEmpty(meta.Artist, meta.Uploader),
		Duration:  int(math.Round(meta.Duration)),
	}

	if w, h, dur, err := probeFileWithFFprobe(ctx, filePath); err == nil {
		res.Width = w
		res.Height = h
		if dur > 0 {
			res.Duration = dur
		}
	}

	return res, cleanup, nil
}

// probe проверяет ссылку до скачивания: отсекает плейлисты, стримы и невалидные URL.
func (y *YTDLP) probe(ctx context.Context, rawURL string) (*probePayload, error) {
	args := []string{
		"--dump-single-json",
		"--flat-playlist",
		"--no-warnings",
		"--no-cache-dir",
		"--", rawURL,
	}

	cmd := exec.CommandContext(ctx, "yt-dlp", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, classifyError(ctx, err, strings.ToLower(stderr.String()))
	}

	var meta probePayload
	if err := json.Unmarshal(stdout.Bytes(), &meta); err != nil {
		return nil, fmt.Errorf("parse yt-dlp metadata: %w", err)
	}

	if meta.Type == "playlist" {
		if len(meta.Entries) == 1 {
			meta = meta.Entries[0]
		} else {
			return nil, ErrPlaylistNotSupported
		}
	}

	if meta.IsLive || meta.LiveStatus == "is_live" || meta.LiveStatus == "is_upcoming" {
		return nil, ErrLiveStream
	}

	return &meta, nil
}

func validateURL(rawURL string) error {
	u, err := url.ParseRequestURI(rawURL)
	if err != nil {
		return ErrInvalidURL
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ErrInvalidURL
	}
	return nil
}

func classifyError(ctx context.Context, runErr error, lowerOutput string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ErrDownloadTimeout
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}

	switch {
	case strings.Contains(lowerOutput, "max-filesize"),
		strings.Contains(lowerOutput, "file is larger than"):
		return ErrFileTooLarge
	case strings.Contains(lowerOutput, "unsupported url"),
		strings.Contains(lowerOutput, "is not a valid url"),
		strings.Contains(lowerOutput, "unable to extract"),
		strings.Contains(lowerOutput, "no video formats found"):
		return ErrInvalidURL
	case strings.Contains(lowerOutput, "private video"),
		strings.Contains(lowerOutput, "video unavailable"),
		strings.Contains(lowerOutput, "sign in to confirm"),
		strings.Contains(lowerOutput, "login required"),
		strings.Contains(lowerOutput, "members-only"),
		strings.Contains(lowerOutput, "http error 403"),
		strings.Contains(lowerOutput, "http error 404"):
		return ErrUnavailable
	default:
		return fmt.Errorf("yt-dlp failed: %w (%s)", runErr, strings.TrimSpace(lowerOutput))
	}
}

func extractFilePath(stdout string) string {
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" && filepath.IsAbs(line) {
			return line
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

type ffprobeOutput struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func probeFileWithFFprobe(ctx context.Context, filePath string) (width, height, duration int, err error) {
	cmd := exec.CommandContext(ctx,
		"ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_streams",
		"-show_format",
		"--", filePath,
	)

	out, err := cmd.Output()
	if err != nil {
		return 0, 0, 0, err
	}

	var data ffprobeOutput
	if err := json.Unmarshal(out, &data); err != nil {
		return 0, 0, 0, err
	}

	for _, s := range data.Streams {
		if s.CodecType == "video" && s.Width > 0 && s.Height > 0 {
			width = s.Width
			height = s.Height
			break
		}
	}

	if d, err := strconv.ParseFloat(data.Format.Duration, 64); err == nil && d > 0 {
		duration = int(math.Round(d))
	}

	return width, height, duration, nil
}