package db

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Each accepted RP-DATA has a durable receipt. Keep the text only until the
// complete message and contact have committed together. Fingerprints alone
// suffice to accept SMSC retransmissions after a lost RP-ACK or a restart.
type imsInboxPart struct {
	IMSI                     string `gorm:"primaryKey;autoIncrement:false"`
	Fingerprint              string `gorm:"primaryKey;autoIncrement:false"`
	Sender, Destination      string
	Ref, RefBits, Seq, Total int
	Text                     string
	Stamp                    time.Time
	Complete                 bool
	CreatedAt                time.Time `gorm:"index"`
}

// AcceptIMSPart commits one network delivery. A nil message with no error is
// a stored fragment, duplicate, or deliberately filtered message, all ACKable.
func AcceptIMSPart(ctx context.Context, imsi, local, sender, dest, fingerprint, text string, stamp time.Time, ref, bits, seq, total int, suppress func(string) bool) (*SMS, error) {
	if DB == nil || imsi == "" || fingerprint == "" || total < 1 || total > 255 || seq < 1 || seq > total {
		return nil, errors.New("invalid IMS inbox delivery")
	}
	if stamp.IsZero() {
		stamp = time.Now()
	}
	local = normalizeSMSLocalPhone(imsi, 1, local, sender, local)
	iccid := GetICCIDForIMSI(imsi)
	var saved *SMS
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		if err := tx.Where("created_at < ?", now.Add(-7*24*time.Hour)).Delete(&imsInboxPart{}).Error; err != nil {
			return err
		}
		p := imsInboxPart{IMSI: imsi, Fingerprint: fingerprint, Sender: sender, Destination: dest, Text: text, Stamp: stamp, Ref: ref, RefBits: bits, Seq: seq, Total: total}
		insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&p)
		if insert.Error != nil {
			return insert.Error
		}
		if insert.RowsAffected == 0 {
			return nil
		}
		parts := []imsInboxPart{p}
		if total > 1 {
			parts = nil
			if err := tx.Where("imsi = ? AND sender = ? AND destination = ? AND ref = ? AND ref_bits = ? AND total = ? AND complete = ?", imsi, sender, dest, ref, bits, total, false).Order("seq").Find(&parts).Error; err != nil {
				return err
			}
			for i, part := range parts {
				if i > 0 && part.Seq == parts[i-1].Seq {
					return errors.New("conflicting IMS multipart segment")
				}
			}
			if len(parts) < total {
				return nil
			}
			var b strings.Builder
			for _, part := range parts {
				b.WriteString(part.Text)
			}
			text = b.String()
			stamp = parts[0].Stamp
		}
		if suppress == nil || !suppress(text) {
			msg := &SMS{IMSI: imsi, ICCID: iccid, Peer: normalizeSMSPeer(1, sender, local), LocalPhone: local, Sender: sender, Recipient: local, Content: text, Type: 1, Timestamp: stamp.Truncate(time.Second)}
			if err := tx.Create(msg).Error; err != nil {
				return err
			}
			if msg.Peer != "" {
				if err := upsertSMSContactFromSMS(tx, msg); err != nil {
					return err
				}
			}
			saved = msg
		}
		ids := make([]string, 0, len(parts))
		for _, part := range parts {
			ids = append(ids, part.Fingerprint)
		}
		return tx.Model(&imsInboxPart{}).Where("imsi = ? AND fingerprint IN ?", imsi, ids).Updates(map[string]any{"complete": true, "text": ""}).Error
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}
