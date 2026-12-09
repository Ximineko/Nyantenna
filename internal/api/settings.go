package api

import (
	"net/http"
	"strings"

	"github.com/ximineko/nyantenna/internal/config"
	"github.com/ximineko/nyantenna/internal/notify"
	"github.com/ximineko/nyantenna/pkg/logger"

	"github.com/gin-gonic/gin"
)

type notificationSettings struct {
	Telegram *config.TelegramConfig `json:"telegram" binding:"required"`
}

func (s *Server) handleGetNotificationSettings(c *gin.Context) {
	c.JSON(http.StatusOK, notificationSettings{Telegram: &s.fullCfg.Telegram})
}

func (s *Server) handleTestTelegram(c *gin.Context) {
	var req notificationSettings
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Telegram.BotToken) == "" || req.Telegram.ChatID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "测试需要 Bot Token 和 Chat ID"})
		return
	}
	tg := req.Telegram
	tg.BotToken = strings.TrimSpace(tg.BotToken)
	tg.BaseURL = strings.TrimSpace(tg.BaseURL)
	tg.Proxy = strings.TrimSpace(tg.Proxy)
	if err := notify.SendTelegramTest(*tg); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) handleUpdateNotificationSettings(c *gin.Context) {
	var req notificationSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "请填写 Telegram 通知设置"})
		return
	}
	tg := req.Telegram
	tg.BotToken = strings.TrimSpace(tg.BotToken)
	tg.BaseURL = strings.TrimSpace(tg.BaseURL)
	tg.Proxy = strings.TrimSpace(tg.Proxy)
	if tg.Enabled && (tg.BotToken == "" || tg.ChatID == 0) {
		c.JSON(http.StatusBadRequest, gin.H{"status": "error", "message": "Telegram 启用时必须填写 bot_token 与 chat_id"})
		return
	}
	if err := config.UpdateNotificationInFile(s.configPath, *tg); err != nil {
		logger.Error("写入通知配置失败", "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": "写入配置文件失败: " + err.Error()})
		return
	}
	s.fullCfg.Telegram = *tg
	if s.notifyMgr != nil {
		if err := s.notifyMgr.UpdateConfig(s.fullCfg); err != nil {
			logger.Error("应用通知配置失败", "err", err)
			c.JSON(http.StatusOK, gin.H{"status": "ok", "applied": false, "warning": "通知配置已写入，但运行时初始化失败: " + err.Error()})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok", "applied": true})
}
