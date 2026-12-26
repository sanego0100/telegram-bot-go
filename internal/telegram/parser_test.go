package telegram

import (
	"testing"
	"unicode/utf16"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/sanego0100/telegram-bot-go/internal/downloader"
)

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

func entityFor(text, sub, typ string) tgbotapi.MessageEntity {
	idx := 0
	for i := 0; i+len(sub) <= len(text); i++ {
		if text[i:i+len(sub)] == sub {
			idx = i
			break
		}
	}
	return tgbotapi.MessageEntity{
		Type:   typ,
		Offset: utf16Len(text[:idx]),
		Length: utf16Len(sub),
	}
}

func TestParseMessage(t *testing.T) {
	const botName = "mybot"
	privateChat := &tgbotapi.Chat{ID: 1, Type: "private"}
	groupChat := &tgbotapi.Chat{ID: -100, Type: "supergroup"}

	tests := []struct {
		name       string
		msg        *tgbotapi.Message
		wantOK     bool
		wantAction Action
		wantMode   downloader.Mode
		wantURL    string
		wantExpl   bool
	}{
		{
			name: "start command in private chat",
			msg: &tgbotapi.Message{
				Chat:     privateChat,
				Text:     "/start",
				Entities: []tgbotapi.MessageEntity{entityFor("/start", "/start", "bot_command")},
			},
			wantOK:     true,
			wantAction: ActionHelp,
			wantExpl:   true,
		},
		{
			name: "help command with bot username in group",
			msg: &tgbotapi.Message{
				Chat:     groupChat,
				Text:     "/help@mybot",
				Entities: []tgbotapi.MessageEntity{entityFor("/help@mybot", "/help@mybot", "bot_command")},
			},
			wantOK:     true,
			wantAction: ActionHelp,
			wantExpl:   true,
		},
		{
			name: "help command for another bot ignored",
			msg: &tgbotapi.Message{
				Chat:     groupChat,
				Text:     "/help@otherbot",
				Entities: []tgbotapi.MessageEntity{entityFor("/help@otherbot", "/help@otherbot", "bot_command")},
			},
			wantOK: false,
		},
		{
			name: "plain link in private chat",
			msg: &tgbotapi.Message{
				Chat: privateChat,
				Text: "https://youtu.be/abc123",
				Entities: []tgbotapi.MessageEntity{
					entityFor("https://youtu.be/abc123", "https://youtu.be/abc123", "url"),
				},
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeVideo,
			wantURL:    "https://youtu.be/abc123",
			wantExpl:   false,
		},
		{
			name: "plain link with mp3 flag in private chat",
			msg: &tgbotapi.Message{
				Chat: privateChat,
				Text: "mp3 https://youtu.be/abc123",
				Entities: []tgbotapi.MessageEntity{
					entityFor("mp3 https://youtu.be/abc123", "https://youtu.be/abc123", "url"),
				},
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeMP3,
			wantURL:    "https://youtu.be/abc123",
			wantExpl:   false,
		},
		{
			name: "plain link without entities fallback in private chat",
			msg: &tgbotapi.Message{
				Chat: privateChat,
				Text: "check https://youtu.be/fallback.",
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeVideo,
			wantURL:    "https://youtu.be/fallback",
			wantExpl:   false,
		},
		{
			name: "plain text without link in private chat ignored",
			msg: &tgbotapi.Message{
				Chat: privateChat,
				Text: "привет как дела",
			},
			wantOK: false,
		},
		{
			name: "plain link in group chat without trigger ignored",
			msg: &tgbotapi.Message{
				Chat: groupChat,
				Text: "https://youtu.be/abc123",
				Entities: []tgbotapi.MessageEntity{
					entityFor("https://youtu.be/abc123", "https://youtu.be/abc123", "url"),
				},
			},
			wantOK: false,
		},
		{
			name: "mention with emoji UTF-16 offset and mp3 flag in group",
			msg: &tgbotapi.Message{
				Chat: groupChat,
				Text: "🎬 @mybot mp3 https://youtu.be/emoji",
				Entities: []tgbotapi.MessageEntity{
					entityFor("🎬 @mybot mp3 https://youtu.be/emoji", "@mybot", "mention"),
					entityFor("🎬 @mybot mp3 https://youtu.be/emoji", "https://youtu.be/emoji", "url"),
				},
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeMP3,
			wantURL:    "https://youtu.be/emoji",
			wantExpl:   true,
		},
		{
			name: "mp3 command replying to message with link",
			msg: &tgbotapi.Message{
				Chat:     groupChat,
				Text:     "/mp3",
				Entities: []tgbotapi.MessageEntity{entityFor("/mp3", "/mp3", "bot_command")},
				ReplyToMessage: &tgbotapi.Message{
					Text: "look at youtu.be/reply1",
					Entities: []tgbotapi.MessageEntity{
						entityFor("look at youtu.be/reply1", "youtu.be/reply1", "url"),
					},
				},
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeMP3,
			wantURL:    "https://youtu.be/reply1",
			wantExpl:   true,
		},
		{
			name: "video command without link returns explicit trigger with empty URL",
			msg: &tgbotapi.Message{
				Chat:     groupChat,
				Text:     "/video",
				Entities: []tgbotapi.MessageEntity{entityFor("/video", "/video", "bot_command")},
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeVideo,
			wantURL:    "",
			wantExpl:   true,
		},
		{
			name: "reply to bot with link in group",
			msg: &tgbotapi.Message{
				Chat: groupChat,
				Text: "https://youtu.be/replied",
				Entities: []tgbotapi.MessageEntity{
					entityFor("https://youtu.be/replied", "https://youtu.be/replied", "url"),
				},
				ReplyToMessage: &tgbotapi.Message{
					From: &tgbotapi.User{UserName: "MyBot"},
					Text: "Send me a link",
				},
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeVideo,
			wantURL:    "https://youtu.be/replied",
			wantExpl:   false,
		},
		{
			name: "reply to bot without link in group ignored",
			msg: &tgbotapi.Message{
				Chat: groupChat,
				Text: "спасибо!",
				ReplyToMessage: &tgbotapi.Message{
					From: &tgbotapi.User{UserName: "mybot"},
					Text: "Done",
				},
			},
			wantOK: false,
		},
		{
			name: "caption with text_link in private chat",
			msg: &tgbotapi.Message{
				Chat:    privateChat,
				Caption: "watch this",
				CaptionEntities: []tgbotapi.MessageEntity{
					{Type: "text_link", Offset: 0, Length: 5, URL: "https://example.com/v"},
				},
			},
			wantOK:     true,
			wantAction: ActionDownload,
			wantMode:   downloader.ModeVideo,
			wantURL:    "https://example.com/v",
			wantExpl:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, ok := ParseMessage(tc.msg, botName)
			if ok != tc.wantOK {
				t.Fatalf("ParseMessage() ok = %v, want %v (req=%+v)", ok, tc.wantOK, req)
			}
			if !ok {
				return
			}
			if req.Action != tc.wantAction {
				t.Errorf("Action = %q, want %q", req.Action, tc.wantAction)
			}
			if req.Mode != tc.wantMode {
				t.Errorf("Mode = %q, want %q", req.Mode, tc.wantMode)
			}
			if req.URL != tc.wantURL {
				t.Errorf("URL = %q, want %q", req.URL, tc.wantURL)
			}
			if req.ExplicitTrigger != tc.wantExpl {
				t.Errorf("ExplicitTrigger = %v, want %v", req.ExplicitTrigger, tc.wantExpl)
			}
		})
	}
}
