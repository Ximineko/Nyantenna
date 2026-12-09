package notify

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ximineko/nyantenna/internal/db"
	"github.com/ximineko/nyantenna/internal/device"
	"github.com/ximineko/nyantenna/pkg/logger"
)

type networkAvailability uint8

const (
	networkUnknown networkAvailability = iota
	networkDown
	networkUp
)

const wifiCallingOffline = "🔴 Wi-Fi Calling 离线"

type stableNetworkState struct {
	current, previous networkAvailability
}

// observe requires two matching samples before announcing a state.
func (s *stableNetworkState) observe(next networkAvailability) bool {
	changed := next != networkUnknown && next == s.previous && next != s.current
	s.previous = next
	if changed {
		s.current = next
	}
	return changed
}

type simNetworkCard struct {
	label, iccid, imsi string
	cellular, wifi     stableNetworkState
}

func (c *simNetworkCard) observe(label string, sim device.SIMNetworkSnapshot, wifiOnline bool, notify func(*simNetworkCard, string)) {
	if sim.ICCID == "" && sim.IMSI == "" {
		c.cellular.previous = networkUnknown
		if c.wifi.current == networkUp && !wifiOnline && c.wifi.observe(networkDown) {
			notify(c, wifiCallingOffline)
		} else if wifiOnline {
			c.wifi.previous = networkUnknown
		}
		return
	}
	sameICCID := sim.ICCID != "" && c.iccid != ""
	if (sameICCID && sim.ICCID != c.iccid) || (!sameICCID && sim.IMSI != "" && c.imsi != "" && sim.IMSI != c.imsi) {
		if c.wifi.current == networkUp {
			notify(c, wifiCallingOffline)
		}
		*c = simNetworkCard{}
	}
	c.label = label
	if sim.ICCID != "" {
		c.iccid = sim.ICCID
	}
	if sim.IMSI != "" {
		c.imsi = sim.IMSI
	}
	cellular := networkUnknown
	if sim.CellularKnown {
		cellular = networkDown
		if sim.CellularRegistered {
			cellular = networkUp
		}
	}
	if c.cellular.observe(cellular) {
		if cellular == networkUp {
			notify(c, "📶 蜂窝有信号")
		} else {
			notify(c, "⚠️ 蜂窝没信号")
		}
	}
	wifi := networkDown
	if wifiOnline {
		wifi = networkUp
	}
	if c.wifi.observe(wifi) {
		if wifiOnline {
			notify(c, "🟢 Wi-Fi Calling 在线")
		} else {
			notify(c, wifiCallingOffline)
		}
	}
}

func (m *Manager) watchSIMNetwork(ctx context.Context, ch Channel) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	cards := make(map[string]*simNetworkCard)
	notify := func(card *simNetworkCard, status string) {
		phone, _ := db.GetPhoneNumberByIMSIOrICCID(card.imsi, card.iccid)
		suffix := card.iccid
		if suffix == "" {
			suffix = card.imsi
		}
		if len(suffix) > 4 {
			suffix = suffix[len(suffix)-4:]
		}
		msg := fmt.Sprintf("%s\n设备  %s\nSIM   尾号 %s", status, card.label, suffix)
		if phone != "" {
			msg += "\n本机号码  " + phone
		}
		go func() {
			if ctx.Err() == nil {
				if err := ch.Send(msg); err != nil {
					logger.Warn("SIM 网络状态通知发送失败", "channel", ch.Name(), "status", status)
				}
			}
		}()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, worker := range m.pool.GetAllWorkers() {
				sim := worker.SIMNetworkSnapshot()
				card := cards[worker.ID]
				if card == nil {
					if sim.ICCID == "" && sim.IMSI == "" {
						continue
					}
					card = &simNetworkCard{}
					cards[worker.ID] = card
				}
				state, _ := m.pool.GetVoWiFiRuntimeState(worker.ID)
				label := NotificationContext{DeviceID: worker.ID, DeviceName: strings.TrimSpace(worker.Config.Name)}.DeviceLabel()
				card.observe(label, sim, state.TunnelReady && state.IMSReady, notify)
			}
			for id, card := range cards {
				if m.pool.GetWorker(id) != nil {
					continue
				}
				if card.wifi.observe(networkDown) {
					notify(card, wifiCallingOffline)
				}
				if card.wifi.current != networkUp {
					delete(cards, id)
				}
			}
		}
	}
}
