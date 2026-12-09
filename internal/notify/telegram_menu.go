package notify

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/ximineko/nyantenna/pkg/logger"
)

const telegramMenuPrefix = "nyan:"

var telegramMenuRows = [...][2]struct {
	label   string
	command string
	style   string
}{
	{{"设备列表", "list", "primary"}, {"设备状态", "status", ""}},
	{{"本机号码", "number", ""}, {"最近短信", "sms", "success"}},
}

func (t *TelegramChannel) sendMenu(help string) error {
	var markdown strings.Builder
	markdown.WriteString("# Nyantenna\n\n")
	for _, row := range telegramMenuRows {
		markdown.WriteString("<tg-button-row>\n")
		for _, button := range row {
			fmt.Fprintf(&markdown, `<tg-button type="callback_data" data="%s%s"`, telegramMenuPrefix, button.command)
			if button.style != "" {
				fmt.Fprintf(&markdown, ` style="%s"`, button.style)
			}
			fmt.Fprintf(&markdown, ">%s</tg-button>\n", button.label)
		}
		markdown.WriteString("</tg-button-row>\n\n")
	}
	_, commands, _ := strings.Cut(help, "\n")
	markdown.WriteString("## 命令用法\n\n```\n")
	markdown.WriteString(commands)
	markdown.WriteString("\n```")
	rich, err := json.Marshal(struct {
		Markdown string `json:"markdown"`
	}{Markdown: markdown.String()})
	if err != nil {
		return err
	}

	result, err := t.api.MakeRequest("sendRichMessage", tgbotapi.Params{
		"chat_id":      strconv.FormatInt(t.chatID, 10),
		"rich_message": string(rich),
	})
	if err == nil || result == nil || result.ErrorCode != http.StatusNotFound {
		return err
	}

	// Older Bot API servers return 404 for sendRichMessage.
	rows := make([][]tgbotapi.InlineKeyboardButton, 0, len(telegramMenuRows))
	for _, row := range telegramMenuRows {
		buttons := make([]tgbotapi.InlineKeyboardButton, 0, len(row))
		for _, button := range row {
			buttons = append(buttons, tgbotapi.NewInlineKeyboardButtonData(button.label, telegramMenuPrefix+button.command))
		}
		rows = append(rows, buttons)
	}
	msg := buildTelegramTextMessage(t.chatID, help)
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(rows...)
	_, err = t.api.Send(msg)
	return err
}

func (t *TelegramChannel) handleCallback(query *tgbotapi.CallbackQuery) {
	reply := tgbotapi.NewCallbackWithAlert(query.ID, "此按钮已失效，请重新发送 /help。")
	var command string
	if query.Message == nil || !t.allowsUser(query.Message.Chat, query.From) {
		reply.Text = "你没有权限使用此按钮。"
	} else {
		for _, row := range telegramMenuRows {
			for _, button := range row {
				if query.Data == telegramMenuPrefix+button.command {
					command = button.command
				}
			}
		}
		if command != "" {
			reply = tgbotapi.NewCallback(query.ID, "")
		}
	}
	if _, err := t.api.Request(reply); err != nil {
		logger.Warn("Telegram 按钮回执失败", "err", strings.ReplaceAll(err.Error(), t.api.Token, "<redacted>"))
		return
	}
	if command != "" {
		t.dispatchCommand(command, nil)
	}
}
