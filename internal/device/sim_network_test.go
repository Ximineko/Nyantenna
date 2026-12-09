package device

import (
	"testing"

	"github.com/ximineko/nyantenna/internal/backend"
	"github.com/ximineko/nyantenna/internal/config"
)

func TestSIMNetworkSnapshotCellularRegistration(t *testing.T) {
	flight := int(backend.ModeRFOff)
	for _, tt := range []struct {
		name, backendMode, registrationText string
		registration                        int
		mode                                *int
		wantKnown, wantRegistered           bool
	}{
		{name: "uninitialized"},
		{name: "searching", registration: 2, wantKnown: true},
		{name: "unregistered", registrationText: "未注册", wantKnown: true},
		{name: "roaming", registration: 5, wantKnown: true, wantRegistered: true},
		{name: "flight mode with stale registration", registration: 1, mode: &flight, wantKnown: true},
		{name: "pure SIM reader", backendMode: backend.BackendPCSC, mode: &flight},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := &Worker{Config: config.DeviceConfig{DeviceBackend: tt.backendMode}}
			w.state.Identity = deviceIdentityState{ICCID: "card-a", Phase: simIdentityPhaseReady}
			w.state.Runtime = deviceRuntimeState{
				RegStatus: tt.registration, RegStatusText: tt.registrationText, OperatingMode: tt.mode,
			}
			got := w.SIMNetworkSnapshot()
			if got.ICCID != "card-a" || got.CellularKnown != tt.wantKnown || got.CellularRegistered != tt.wantRegistered {
				t.Fatalf("snapshot = %+v, want ICCID card-a, known=%t, registered=%t", got, tt.wantKnown, tt.wantRegistered)
			}
		})
	}
}
