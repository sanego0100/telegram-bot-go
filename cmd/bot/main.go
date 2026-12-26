package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/sanego0100/telegram-bot-go/internal/config"
	"github.com/sanego0100/telegram-bot-go/internal/downloader"
	"github.com/sanego0100/telegram-bot-go/internal/telegram"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	dl, err := downloader.New(cfg.DownloadDir, cfg.MaxFileSizeMB)
	if err != nil {
		log.Fatalf("downloader init error: %v", err)
	}
	if err := dl.CleanupStale(); err != nil {
		log.Printf("warning: stale cleanup failed: %v", err)
	}

	bot, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		log.Fatalf("telegram init error: %v", err)
	}

	if cfg.BotUsername == "" {
		cfg.BotUsername = strings.TrimPrefix(strings.TrimSpace(bot.Self.UserName), "@")
	}
	if cfg.BotUsername == "" {
		log.Fatal("config error: BOT_USERNAME is not set and Telegram API returned empty username")
	}

	// Регистрируем подсказки команд в меню Telegram
	commands := tgbotapi.NewSetMyCommands(
		tgbotapi.BotCommand{Command: "video", Description: "Скачать видео (ссылка или ответ на сообщение)"},
		tgbotapi.BotCommand{Command: "mp3", Description: "Скачать только аудио в MP3 (ссылка или ответ)"},
		tgbotapi.BotCommand{Command: "help", Description: "Показать справку по использованию бота"},
	)
	if _, err := bot.Request(commands); err != nil {
		log.Printf("warning: failed to register bot commands: %v", err)
	}

	log.Printf("Authorized on @%s (max concurrent: %d, max size: %dMB)",
		cfg.BotUsername, cfg.MaxConcurrentDownloads, cfg.MaxFileSizeMB)

	handler := telegram.NewHandler(bot, cfg, dl)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	updates := bot.GetUpdatesChan(u)

	var wg sync.WaitGroup

	for {
		select {
		case <-ctx.Done():
			log.Println("Shutdown signal received, waiting for active jobs...")
			bot.StopReceivingUpdates()
			wg.Wait()
			log.Println("Shutdown complete.")
			return
		case update, ok := <-updates:
			if !ok {
				wg.Wait()
				return
			}
			wg.Add(1)
			go func(upd tgbotapi.Update) {
				defer wg.Done()
				handler.HandleUpdate(ctx, upd)
			}(update)
		}
	}
}
