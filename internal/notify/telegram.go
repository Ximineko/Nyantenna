package notify

import (
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ximineko/nyantenna/internal/config"
	"github.com/ximineko/nyantenna/pkg/logger"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// TelegramChannel 实现 Channel 接口的 Telegram 通知渠道
type TelegramChannel struct {
	api      *tgbotapi.BotAPI
	chatID   int64
	adminID  int64
	handlers map[string]CommandHandler
}

// NewTelegramChannel 根据配置创建 Telegram 渠道
func NewTelegramChannel(cfg config.TelegramConfig) (*TelegramChannel, error) {
	if !cfg.Enabled {
		return nil, nil
	}

	bot, _, err := newTelegramBot(cfg, 120*time.Second)
	if err != nil {
		return nil, err
	}
	logger.Info("已授权账户 (TG)", "username", bot.Self.UserName)
	return &TelegramChannel{
		api:      bot,
		chatID:   cfg.ChatID,
		adminID:  cfg.AdminID,
		handlers: make(map[string]CommandHandler),
	}, nil
}

// SendTelegramTest sends only a fixed test message and never starts polling.
func SendTelegramTest(cfg config.TelegramConfig) error {
	bot, client, err := newTelegramBot(cfg, 5*time.Second)
	if err != nil {
		return fmt.Errorf("无法连接 Telegram，请检查 Bot Token、API 地址和代理")
	}
	defer client.CloseIdleConnections()
	_, err = bot.Send(buildTelegramTextMessage(cfg.ChatID, "Nyantenna 测试通知：Telegram 通道连接成功。"))
	if err != nil {
		return fmt.Errorf("Telegram 发送失败，请检查 Chat ID、机器人是否已加入会话及其发言权限")
	}
	return nil
}

func newTelegramBot(cfg config.TelegramConfig, timeout time.Duration) (*tgbotapi.BotAPI, *http.Client, error) {
	endpoint := tgbotapi.APIEndpoint
	if cfg.BaseURL != "" {
		endpoint = cfg.BaseURL
		if !strings.Contains(endpoint, "bot%s/%s") {
			endpoint = strings.TrimSuffix(endpoint, "/") + "/bot%s/%s"
		}
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.Proxy != "" {
		proxyURL, err := url.Parse(cfg.Proxy)
		if err != nil {
			return nil, nil, fmt.Errorf("Telegram 代理地址无效")
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}

	httpClient := &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}

	bot, err := tgbotapi.NewBotAPIWithClient(cfg.BotToken, endpoint, httpClient)
	if err != nil {
		transport.CloseIdleConnections()
		msg := err.Error()
		if cfg.BotToken != "" {
			msg = strings.ReplaceAll(msg, cfg.BotToken, "<redacted>")
		}
		return nil, nil, fmt.Errorf("创建 telegram bot 失败: %s", msg)
	}

	return bot, httpClient, nil
}

func (t *TelegramChannel) Name() string { return "telegram" }

func buildTelegramTextMessage(chatID int64, text string) tgbotapi.MessageConfig {
	// 过滤非法的 UTF-8 字符，防止 Telegram API 报错
	cleanText := strings.Map(func(r rune) rune {
		if r == utf8.RuneError {
			return -1 // 丢弃非法字符
		}
		return r
	}, text)

	escaped := html.EscapeString(cleanText)
	msg := tgbotapi.NewMessage(chatID, escaped)
	// 使用 HTML 模式，但先转义短信原文，避免 "<#>" 等内容被当作标签解析。
	msg.ParseMode = "HTML"
	return msg
}

func (t *TelegramChannel) Send(text string) error {
	if t == nil || t.api == nil {
		return nil
	}

	msg := buildTelegramTextMessage(t.chatID, text)
	_, err := t.api.Send(msg)
	if err != nil {
		logger.Error("发送 telegram 消息失败", "err", err)
		return err
	}
	return nil
}

func (t *TelegramChannel) RegisterCommand(cmd string, handler CommandHandler) {
	if t == nil {
		return
	}
	t.handlers[cmd] = handler
	logger.Info("注册 Telegram 命令", "command", "/"+cmd)
}

// tgCommandContext 实现了 CommandContext 接口
type tgCommandContext struct {
	channel *TelegramChannel
}

func (c *tgCommandContext) Reply(text string) {
	if c == nil || c.channel == nil {
		return
	}
	// 避免 Telegram API 短时阻塞拖住命令处理主循环
	go func() {
		_ = c.channel.Send(text)
	}()
}

func (t *TelegramChannel) allowsCommand(m *tgbotapi.Message) bool {
	if m == nil || m.SenderChat != nil {
		return false
	}
	return t.allowsUser(m.Chat, m.From)
}

func (t *TelegramChannel) allowsUser(chat *tgbotapi.Chat, user *tgbotapi.User) bool {
	if chat == nil || chat.ID != t.chatID || user == nil || user.IsBot {
		return false
	}
	if t.adminID != 0 {
		return user.ID == t.adminID
	}
	// An unconfigured group is notification-only; a private chat has one owner.
	return chat.Type == "private" && user.ID == t.chatID
}

// Start 启动 Telegram long-polling 命令监听（阻塞式）
func (t *TelegramChannel) Start() error {
	if t == nil || t.api == nil {
		return nil
	}

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60
	u.AllowedUpdates = []string{"message", "callback_query"}

	updates := t.api.GetUpdatesChan(u)
	logger.Info("Telegram Bot 命令监听已启动")

	for update := range updates {
		if update.CallbackQuery != nil {
			t.handleCallback(update.CallbackQuery)
			continue
		}
		if update.Message == nil || !update.Message.IsCommand() {
			continue
		}

		if !t.allowsCommand(update.Message) {
			continue
		}

		command := update.Message.Command()
		if command == "help" || command == "start" {
			if help := t.handlers["help"]; help != nil {
				ctx := &tgCommandContext{channel: t}
				text := t.invokeHandler(help, ctx, "help", nil)
				if text != "" {
					if err := t.sendMenu(text); err != nil {
						logger.Warn("Telegram 菜单发送失败", "err", strings.ReplaceAll(err.Error(), t.api.Token, "<redacted>"))
					}
				}
			}
			continue
		}
		t.dispatchCommand(command, strings.Fields(update.Message.CommandArguments()))
	}
	return nil
}

func (t *TelegramChannel) dispatchCommand(command string, args []string) {
	logger.Info("收到 Telegram 命令", "command", command)
	ctx := &tgCommandContext{channel: t}
	handler, ok := t.handlers[command]
	if !ok {
		ctx.Reply(unknownCommandReply(command))
		return
	}
	if response := t.invokeHandler(handler, ctx, command, args); response != "" {
		ctx.Reply(response)
	}
}

// invokeHandler 执行命令处理器，捕获 panic 避免单个命令异常拖垮整个长轮询循环
func (t *TelegramChannel) invokeHandler(handler CommandHandler, ctx CommandContext, command string, args []string) (response string) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error("Telegram 命令处理器 panic", "command", command, "recover", r)
			response = ""
		}
	}()
	return handler(ctx, args)
}

func (t *TelegramChannel) Close() error {
	if t == nil || t.api == nil {
		return nil
	}
	t.api.StopReceivingUpdates()
	return nil
}
