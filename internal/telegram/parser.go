package telegram

import (
	"strings"
	"unicode/utf16"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/sanego0100/telegram-bot-go/internal/downloader"
)

type Request struct {
	URL             string
	Mode            downloader.Mode
	ExplicitTrigger bool // true если пользователя пинганули через @bot или команду /video, /mp3
}

// ParseMessage определяет, обращено ли сообщение к боту, извлекает режим (video/mp3) и ссылку.
// Поддерживает текст, подписи (caption) и ответы (reply) на сообщения со ссылкой.
func ParseMessage(msg *tgbotapi.Message, botUsername string) (Request, bool) {
	text, entities := messageTextAndEntities(msg)
	if text == "" {
		return Request{}, false
	}

	botLower := strings.ToLower(botUsername)
	var (
		mentioned       bool
		commandMatched  bool
		commandForOther bool
		mode            = downloader.ModeVideo
		modeSet         bool
	)

	for _, ent := range entities {
		raw := sliceUTF16(text, ent.Offset, ent.Length)
		switch ent.Type {
		case "mention":
			if strings.EqualFold(strings.TrimPrefix(raw, "@"), botLower) {
				mentioned = true
			}
		case "bot_command":
			cmd, target, hasTarget := parseBotCommand(raw)
			if hasTarget && !strings.EqualFold(target, botLower) {
				commandForOther = true
				continue
			}
			switch cmd {
			case "mp3":
				mode = downloader.ModeMP3
				modeSet = true
				commandMatched = true
			case "video":
				mode = downloader.ModeVideo
				modeSet = true
				commandMatched = true
			}
		}
	}

	if commandForOther && !mentioned {
		return Request{}, false
	}

	repliedToBot := msg.ReplyToMessage != nil &&
		msg.ReplyToMessage.From != nil &&
		strings.EqualFold(msg.ReplyToMessage.From.UserName, botLower)

	explicitTrigger := mentioned || commandMatched
	if !explicitTrigger && !repliedToBot {
		return Request{}, false
	}

	// Если режим не задан командой (/mp3 или /video), ищем текстовый флаг (mp3 / video)
	if !modeSet {
		if detected, ok := extractModeFlag(text); ok {
			mode = detected
		}
	}

	targetURL := extractFirstURL(text, entities)
	if targetURL == "" && msg.ReplyToMessage != nil {
		replyText, replyEntities := messageTextAndEntities(msg.ReplyToMessage)
		targetURL = extractFirstURL(replyText, replyEntities)
	}

	// Если просто ответили на сообщение бота без упоминания, команды и ссылки — молчим
	if targetURL == "" && !explicitTrigger {
		return Request{}, false
	}

	return Request{
		URL:             targetURL,
		Mode:            mode,
		ExplicitTrigger: explicitTrigger,
	}, true
}

func messageTextAndEntities(msg *tgbotapi.Message) (string, []tgbotapi.MessageEntity) {
	if msg == nil {
		return "", nil
	}
	if msg.Text != "" {
		return msg.Text, msg.Entities
	}
	if msg.Caption != "" {
		return msg.Caption, msg.CaptionEntities
	}
	return "", nil
}

func parseBotCommand(raw string) (cmd, target string, hasTarget bool) {
	trimmed := strings.TrimPrefix(strings.ToLower(raw), "/")
	cmd, target, hasTarget = strings.Cut(trimmed, "@")
	return cmd, target, hasTarget
}

func extractModeFlag(text string) (downloader.Mode, bool) {
	for _, field := range strings.Fields(text) {
		token := strings.ToLower(strings.TrimLeft(field, "-/"))
		switch token {
		case "mp3", "audio":
			return downloader.ModeMP3, true
		case "video":
			return downloader.ModeVideo, true
		}
	}
	return downloader.ModeVideo, false
}

func extractFirstURL(text string, entities []tgbotapi.MessageEntity) string {
	for _, ent := range entities {
		switch ent.Type {
		case "text_link":
			if ent.URL != "" {
				return ent.URL
			}
		case "url":
			raw := strings.TrimSpace(sliceUTF16(text, ent.Offset, ent.Length))
			if raw == "" {
				continue
			}
			if !strings.HasPrefix(strings.ToLower(raw), "http://") &&
				!strings.HasPrefix(strings.ToLower(raw), "https://") {
				raw = "https://" + raw
			}
			return raw
		}
	}
	return ""
}

// sliceUTF16 корректно извлекает подстроку по смещениям Telegram API (в кодовых единицах UTF-16).
func sliceUTF16(s string, offset, length int) string {
	if offset < 0 || length <= 0 {
		return ""
	}
	encoded := utf16.Encode([]rune(s))
	if offset >= len(encoded) {
		return ""
	}
	end := offset + length
	if end > len(encoded) {
		end = len(encoded)
	}
	return string(utf16.Decode(encoded[offset:end]))
}