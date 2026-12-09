package notify

import (
	"slices"
	"testing"

	"github.com/ximineko/nyantenna/internal/device"
)

func TestSIMNetworkNotifiesEachStableTransition(t *testing.T) {
	var card simNetworkCard
	sim := device.SIMNetworkSnapshot{ICCID: "card-a", CellularKnown: true}
	var got []string
	notify := func(c *simNetworkCard, status string) {
		got = append(got, c.iccid+" "+status)
	}
	for _, sample := range []struct {
		cellular, wifi bool
	}{
		{true, true}, {true, true}, {true, true},
		{false, false}, {true, true},
		{false, true}, {false, true},
		{false, false}, {false, false},
		{true, false}, {true, false},
		{true, true}, {true, true},
	} {
		sim.CellularRegistered = sample.cellular
		card.observe("device", sim, sample.wifi, notify)
	}
	want := []string{
		"card-a 📶 蜂窝有信号",
		"card-a 🟢 Wi-Fi Calling 在线",
		"card-a ⚠️ 蜂窝没信号",
		"card-a 🔴 Wi-Fi Calling 离线",
		"card-a 📶 蜂窝有信号",
		"card-a 🟢 Wi-Fi Calling 在线",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("notifications = %q, want %q", got, want)
	}
}

func TestSIMNetworkIdentifiesReplacementAndHandlesReaderRemoval(t *testing.T) {
	var card simNetworkCard
	var got []string
	notify := func(c *simNetworkCard, status string) {
		got = append(got, c.iccid+" "+status)
	}
	cardA := device.SIMNetworkSnapshot{ICCID: "card-a"}
	cardB := device.SIMNetworkSnapshot{ICCID: "card-b"}
	for _, sim := range []device.SIMNetworkSnapshot{cardA, cardA, cardB, cardB} {
		card.observe("reader", sim, true, notify)
	}
	card.observe("reader", device.SIMNetworkSnapshot{}, false, notify)
	card.observe("reader", device.SIMNetworkSnapshot{}, false, notify)
	card.observe("reader", device.SIMNetworkSnapshot{}, false, notify)
	want := []string{
		"card-a 🟢 Wi-Fi Calling 在线",
		"card-a 🔴 Wi-Fi Calling 离线",
		"card-b 🟢 Wi-Fi Calling 在线",
		"card-b 🔴 Wi-Fi Calling 离线",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("notifications = %q, want %q", got, want)
	}
}
