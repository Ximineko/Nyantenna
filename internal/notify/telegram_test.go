package notify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/ximineko/nyantenna/internal/config"
)

func TestBuildTelegramTextMessageKeepsRawSMSContent(t *testing.T) {
	t.Parallel()

	text := "📩 收到新短信\n内容: <#> 验证码 #123456 <b>TAG</b>"
	msg := buildTelegramTextMessage(12345, text)

	wantText := "📩 收到新短信\n内容: &lt;#&gt; 验证码 #123456 &lt;b&gt;TAG&lt;/b&gt;"
	if msg.Text != wantText {
		t.Fatalf("Text = %q, want %q", msg.Text, wantText)
	}
	if msg.ParseMode != "HTML" {
		t.Fatalf("ParseMode = %q, want HTML", msg.ParseMode)
	}
	if msg.ChatID != 12345 {
		t.Fatalf("ChatID = %d, want 12345", msg.ChatID)
	}
}

func TestUnknownCommandReplyUsesPlainTemplate(t *testing.T) {
	t.Parallel()

	got := unknownCommandReply("badcmd")
	want := "未知命令 / badcmd\n提示    请检查命令名或使用 /list、/status、/send 等已注册命令"
	if got != want {
		t.Fatalf("unknownCommandReply() = %q, want %q", got, want)
	}
}

func TestTelegramCommandPermissions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		chatID  int64
		adminID int64
		message *tgbotapi.Message
		want    bool
	}{
		{"private owner", 42, 0, &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: 42, Type: "private"}, From: &tgbotapi.User{ID: 42}}, true},
		{"group admin", -100, 42, &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: -100, Type: "supergroup"}, From: &tgbotapi.User{ID: 42}}, true},
		{"group member", -100, 42, &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: -100, Type: "supergroup"}, From: &tgbotapi.User{ID: 77}}, false},
		{"group without admin", -100, 0, &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: -100, Type: "supergroup"}, From: &tgbotapi.User{ID: 42}}, false},
		{"admin in another chat", -100, 42, &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: -200}, From: &tgbotapi.User{ID: 42}}, false},
		{"sent as a channel", -100, 42, &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: -100}, From: &tgbotapi.User{ID: 42}, SenderChat: &tgbotapi.Chat{ID: -200}}, false},
		{"missing sender", -100, 42, &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: -100}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			channel := TelegramChannel{chatID: tt.chatID, adminID: tt.adminID}
			if got := channel.allowsCommand(tt.message); got != tt.want {
				t.Fatalf("allowsCommand() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestTelegramMenuUsesRichMarkdownAndFallsBackOnUnsupportedAPI(t *testing.T) {
	for _, richStatus := range []int{http.StatusOK, http.StatusNotFound, http.StatusTooManyRequests} {
		t.Run(http.StatusText(richStatus), func(t *testing.T) {
			fallback := make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/getMe"):
					_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true}}`))
				case strings.HasSuffix(r.URL.Path, "/sendRichMessage"):
					var body struct{ Markdown string }
					err := json.Unmarshal([]byte(r.FormValue("rich_message")), &body)
					if err != nil || r.FormValue("chat_id") != "42" || !strings.Contains(body.Markdown, `data="nyan:status"`) {
						t.Errorf("invalid rich menu: %q (%v)", body.Markdown, err)
					}
					w.WriteHeader(richStatus)
					if richStatus == http.StatusOK {
						_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
					} else {
						_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": richStatus, "description": http.StatusText(richStatus)})
					}
				case strings.HasSuffix(r.URL.Path, "/sendMessage"):
					fallback <- struct{}{}
					if !strings.Contains(r.FormValue("reply_markup"), `"callback_data":"nyan:status"`) {
						t.Error("fallback menu missing the status button")
					}
					_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
				default:
					t.Errorf("unexpected method %s", r.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			ch, err := NewTelegramChannel(config.TelegramConfig{Enabled: true, BotToken: "test", BaseURL: server.URL, ChatID: 42})
			if err != nil {
				t.Fatal(err)
			}
			if err := ch.sendMenu("Nyantenna 命令\n/status"); (err != nil) != (richStatus == http.StatusTooManyRequests) {
				t.Fatalf("sendMenu() error = %v", err)
			}
			if (len(fallback) == 1) != (richStatus == http.StatusNotFound) {
				t.Fatal("fallback should be sent only for an unavailable API method")
			}
		})
	}
}

func TestTelegramMenuCallbacksRequireAuthorizedUserAndReadOnlyAction(t *testing.T) {
	answers := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"is_bot":true}}`))
		case strings.HasSuffix(r.URL.Path, "/answerCallbackQuery"):
			answers <- r.FormValue("text")
			_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
		default:
			t.Errorf("unexpected method %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	ch, err := NewTelegramChannel(config.TelegramConfig{
		Enabled: true, BotToken: "test", BaseURL: server.URL, ChatID: -100, AdminID: 42,
	})
	if err != nil {
		t.Fatal(err)
	}
	dispatched := 0
	ch.RegisterCommand("status", func(CommandContext, []string) string {
		dispatched++
		return ""
	})
	ch.RegisterCommand("send", func(CommandContext, []string) string {
		t.Error("send must not be callable from a button")
		return ""
	})
	for _, tt := range []struct {
		user, chat int64
		data       string
		wantReply  string
	}{
		{77, -100, "nyan:status", "没有权限"},
		{42, -200, "nyan:status", "没有权限"},
		{42, -100, "nyan:send", "按钮已失效"},
		{42, -100, "nyan:status", ""},
	} {
		ch.handleCallback(&tgbotapi.CallbackQuery{
			ID: "test", From: &tgbotapi.User{ID: tt.user},
			Message: &tgbotapi.Message{Chat: &tgbotapi.Chat{ID: tt.chat, Type: "supergroup"}},
			Data:    tt.data,
		})
		select {
		case reply := <-answers:
			if tt.wantReply == "" && reply != "" || !strings.Contains(reply, tt.wantReply) {
				t.Errorf("callback answer = %q, want %q", reply, tt.wantReply)
			}
		default:
			t.Error("missing callback answer")
		}
	}
	if dispatched != 1 {
		t.Fatalf("status dispatched %d times, want 1", dispatched)
	}
}
