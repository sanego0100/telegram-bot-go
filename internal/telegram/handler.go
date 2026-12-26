package telegram

import (
	"context"
	"fmt"
	"log"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/sanego0100/telegram-bot-go/internal/config"
	"github.com/sanego0100/telegram-bot-go/internal/downloader"
)

type Handler struct {
	bot        *tgbotapi.BotAPI
	cfg        *config.Config
	downloader *downloader.YTDLP
	sem        chan struct{}
}

func NewHandler(bot *tgbotapi.BotAPI, cfg *config.Config, dl *downloader.YTDLP) *Handler {
	return &Handler{
		bot:        bot,
		cfg:        cfg,
		downloader: dl,
		sem:        make(chan struct{}, cfg.MaxConcurrentDownloads),
	}
}

func (h *Handler) HandleUpdate(rootCtx context.Context, update tgbotapi.Update) {
	if update.Message == nil {
		return
	}
	msg := update.Message
	if !h.cfg.IsChatAllowed(msg.Chat.ID) {
		return
	}
	req, ok := ParseMessage(msg, h.cfg.BotUsername)
	if !ok {
		return
	}
	if req.Action == ActionHelp {
		h.replyText(msg.Chat.ID, msg.MessageID, h.helpText())
		return
	}
	if req.URL == "" {
		usage := fmt.Sprintf(
			"Не найдена действительная ссылка.\n\nПримеры:\n• Просто отправьте ссылку в личном чате\n• @%s https://...\n• @%s mp3 https://...\n• /mp3 или /video в ответ на сообщение со ссылкой",
			h.cfg.BotUsername, h.cfg.BotUsername,
		)
		h.replyText(msg.Chat.ID, msg.MessageID, usage)
		return
	}
	statusID := h.sendStatus(msg.Chat.ID, msg.MessageID, "Проверяю ссылку...")

	// Ограничение числа одновременных загрузок
	select {
	case h.sem <- struct{}{}:
	default:
		h.editOrSend(msg.Chat.ID, statusID, "Очередь занята, жду свободный слот...")
		select {
		case h.sem <- struct{}{}:
		case <-rootCtx.Done():
			h.editOrSend(msg.Chat.ID, statusID, "Загрузка отменена: бот перезагружается.")
			return
		}
	}
	defer func() { <-h.sem }()

	if req.Mode == downloader.ModeMP3 {
		h.editOrSend(msg.Chat.ID, statusID, "Скачиваю и конвертирую в MP3...")
	} else {
		h.editOrSend(msg.Chat.ID, statusID, "Скачиваю видео...")
	}

	ctx, cancel := context.WithTimeout(rootCtx, 3*time.Minute)
	defer cancel()

	res, cleanup, err := h.downloader.Download(ctx, req.URL, req.Mode)
	if err != nil {
		log.Printf("download error (chat=%d, url=%s, mode=%s): %v", msg.Chat.ID, req.URL, req.Mode, err)
		h.editOrSend(msg.Chat.ID, statusID, downloader.UserFriendlyError(err, h.cfg.MaxFileSizeMB))
		return
	}
	defer cleanup()

	h.editOrSend(msg.Chat.ID, statusID, "Отправляю в Telegram...")

	if err := h.sendMedia(msg.Chat.ID, msg.MessageID, req.Mode, res); err != nil {
		log.Printf("upload error (chat=%d, file=%s): %v", msg.Chat.ID, res.FilePath, err)
		h.editOrSend(msg.Chat.ID, statusID, "Не удалось загрузить файл в Telegram.")
		return
	}

	if statusID != 0 {
		_, _ = h.bot.Request(tgbotapi.NewDeleteMessage(msg.Chat.ID, statusID))
	}
}

func (h *Handler) helpText() string {
	return fmt.Sprintf(
		"Привет! Я скачиваю видео и аудио (MP3) по ссылкам.\n\n"+
			"В личном чате:\n"+
			"• https://... — скачать видео\n"+
			"• mp3 https://... — скачать аудио в MP3\n\n"+
			"В группах:\n"+
			"• @%s https://... или /video https://...\n"+
			"• @%s mp3 https://... или /mp3 https://...\n"+
			"• /video или /mp3 в ответ на сообщение со ссылкой\n\n"+
			"Максимальный размер файла: %d МБ.",
		h.cfg.BotUsername, h.cfg.BotUsername, h.cfg.MaxFileSizeMB,
	)
}

func (h *Handler) sendMedia(chatID int64, replyToID int, mode downloader.Mode, res *downloader.Result) error {
	if mode == downloader.ModeMP3 {
		audio := tgbotapi.NewAudio(chatID, tgbotapi.FilePath(res.FilePath))
		audio.ReplyToMessageID = replyToID
		audio.Title = res.Title
		audio.Performer = res.Performer
		audio.Duration = res.Duration
		_, err := h.bot.Send(audio)
		return err
	}

	video := tgbotapi.NewVideo(chatID, tgbotapi.FilePath(res.FilePath))
	video.ReplyToMessageID = replyToID
	video.SupportsStreaming = true
	video.Duration = res.Duration

	if _, err := h.bot.Send(video); err != nil {
		// Fallback на документ, если Telegram не принял видеопоток
		doc := tgbotapi.NewDocument(chatID, tgbotapi.FilePath(res.FilePath))
		doc.ReplyToMessageID = replyToID
		_, docErr := h.bot.Send(doc)
		return docErr
	}
	return nil
}

func (h *Handler) sendStatus(chatID int64, replyToID int, text string) int {
	m := tgbotapi.NewMessage(chatID, text)
	m.ReplyToMessageID = replyToID
	sent, err := h.bot.Send(m)
	if err != nil {
		log.Printf("send status error: %v", err)
		return 0
	}
	return sent.MessageID
}

func (h *Handler) replyText(chatID int64, replyToID int, text string) {
	m := tgbotapi.NewMessage(chatID, text)
	m.ReplyToMessageID = replyToID
	if _, err := h.bot.Send(m); err != nil {
		log.Printf("reply error: %v", err)
	}
}

func (h *Handler) editOrSend(chatID int64, messageID int, text string) {
	if messageID != 0 {
		edit := tgbotapi.NewEditMessageText(chatID, messageID, text)
		if _, err := h.bot.Send(edit); err == nil {
			return
		}
	}
	_, _ = h.bot.Send(tgbotapi.NewMessage(chatID, text))
}
