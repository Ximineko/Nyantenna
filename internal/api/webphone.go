package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/iniwex5/vowifi-go/runtimehost/voiceclient"
	"github.com/ximineko/nyantenna/pkg/logger"
)

type handsetCommand struct {
	Type   string `json:"type"`
	Token  string `json:"token"`
	Device string `json:"device_id"`
	ID     string `json:"call_id"`
	Number string `json:"number"`
}

func phoneOrigin(r *http.Request) bool {
	o, e := url.Parse(r.Header.Get("Origin"))
	if e != nil || !strings.EqualFold(o.Host, r.Host) || o.User != nil || (o.Scheme != "http" && o.Scheme != "https") {
		return false
	}
	host := strings.ToLower(o.Hostname())
	return o.Scheme == "https" || host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// Browser WebSocket clients cannot set Authorization. Authenticate their first
// frame before looking up a device; never put a bearer credential in the URL.
func (s *Server) handleWebPhone(c *gin.Context) {
	if s.voiceGW == nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if !phoneOrigin(c.Request) {
		logger.Warn("browser handset origin rejected")
		c.Status(http.StatusForbidden)
		return
	}
	select {
	case s.phoneSlots <- struct{}{}:
		defer func() { <-s.phoneSlots }()
	default:
		c.Status(http.StatusTooManyRequests)
		return
	}
	up := websocket.Upgrader{CheckOrigin: phoneOrigin, HandshakeTimeout: 5 * time.Second}
	ws, err := up.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	ws.SetReadLimit(4096)
	ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	var cmd handsetCommand
	kind, data, err := ws.ReadMessage()
	if err != nil || kind != websocket.TextMessage || json.Unmarshal(data, &cmd) != nil || cmd.Type != "login" || !s.isSessionTokenValid(cmd.Token, time.Now()) {
		logger.Warn("browser handset authentication rejected", "reason", "invalid_first_frame_or_session")
		ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "unauthorized"), time.Now().Add(time.Second))
		return
	}
	logger.Info("browser handset authentication accepted")
	token := cmd.Token
	cmd.Token = ""
	h, err := s.voiceGW.OpenHandset(cmd.Device)
	if err != nil {
		logger.Warn("本地电话端点接入失败", "err", err)
		_ = ws.WriteJSON(voiceclient.HandsetEvent{Type: "error", Message: "本地电话端点暂不可用"})
		_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseTryAgainLater, "handset unavailable or in use"), time.Now().Add(time.Second))
		return
	}
	logger.Info("browser handset attached")
	defer h.Close()
	ws.SetReadDeadline(time.Now().Add(45 * time.Second))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(45 * time.Second)) })
	done := make(chan struct{})
	defer close(done)
	faults := make(chan string, 2)
	go func() {
		defer ws.Close()
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		ws.SetWriteDeadline(time.Now().Add(3 * time.Second))
		if ws.WriteJSON(voiceclient.HandsetEvent{Type: "ready"}) != nil {
			return
		}
		for {
			ws.SetWriteDeadline(time.Now().Add(20 * time.Second))
			select {
			case <-done:
				return
			case <-s.shutdownCh:
				return
			case <-h.Done():
				return
			case <-tick.C:
				if !s.isSessionTokenValid(token, time.Now()) || ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)) != nil {
					return
				}
			case e := <-h.Events():
				if ws.WriteJSON(e) != nil {
					return
				}
			case msg := <-faults:
				if ws.WriteJSON(voiceclient.HandsetEvent{Type: "error", Message: msg}) != nil {
					return
				}
			case sample := <-h.Playback():
				if ws.WriteMessage(websocket.BinaryMessage, sample) != nil {
					return
				}
			}
		}
	}()
	for {
		k, b, err := ws.ReadMessage()
		if err != nil {
			return
		}
		switch k {
		case websocket.BinaryMessage:
			if len(b) != 160 || h.Capture(b) != nil {
				return
			}
		case websocket.TextMessage:
			var op handsetCommand
			if json.Unmarshal(b, &op) != nil {
				return
			}
			if !s.isSessionTokenValid(token, time.Now()) {
				return
			}
			if err := h.Control(c.Request.Context(), op.Type, op.ID, op.Number); err != nil {
				select {
				case faults <- err.Error():
				default:
					return
				}
			}
		default:
			return
		}
	}
}
