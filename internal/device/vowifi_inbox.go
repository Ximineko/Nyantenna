package device

import (
	"context"
	"errors"

	"github.com/iniwex5/vowifi-go/runtimehost/eventhost"
	"github.com/ximineko/nyantenna/internal/db"
	"github.com/ximineko/nyantenna/internal/smsnotify"
)

func (d poolVoWiFiRuntimeDispatcher) AcceptSMSPart(ctx context.Context, p eventhost.SMSPart) error {
	recorder := vowifiSMSHistoryRecorder{pool: d.pool}
	imsi := recorder.resolveIMSI(p.DeviceID, "")
	if imsi == "" {
		return errors.New("no SIM identity for inbound SMS")
	}
	msg, err := db.AcceptIMSPart(ctx, imsi, recorder.localPhone(imsi), p.Sender, p.Recipient, p.Fingerprint, p.Text, p.Timestamp, p.Ref, p.RefBits, p.Seq, p.Total, smsnotify.ShouldSuppressReceivedSMS)
	if err != nil || msg == nil {
		return err
	}
	notifier := d.pool.getNotifier()
	if notifier != nil {
		if n, ok := notifier.(SMSSourceNotifier); ok {
			n.NotifySMSWithSource(p.DeviceID, msg.Sender, msg.Content, "VoWiFi", msg.Timestamp)
		} else {
			notifier.NotifySMS(p.DeviceID, msg.Sender, msg.Content, msg.Timestamp)
		}
	}
	return nil
}
