package db

import (
	"context"
	"testing"
	"time"
)

func TestIMSInboxRetriesFinalSegmentAfterFailedCommit(t *testing.T) {
	initSMSDeleteTestDB(t)
	deliver := func(seq int, key, text string) (*SMS, error) {
		return AcceptIMSPart(context.Background(), "test-sim", "local", "peer", "dest", key, text, time.Unix(100, 0), 8, 8, seq, 2, nil)
	}
	if msg, err := deliver(2, "second", "B"); err != nil || msg != nil {
		t.Fatalf("stage: %v %v", msg, err)
	}
	if err := DB.Exec(`CREATE TRIGGER fail_sms BEFORE INSERT ON sms BEGIN SELECT RAISE(ABORT,'injected write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := deliver(1, "first", "A"); err == nil {
		t.Fatal("lost commit accepted")
	}
	if err := DB.Exec(`DROP TRIGGER fail_sms`).Error; err != nil {
		t.Fatal(err)
	}
	msg, err := deliver(1, "first", "A")
	if err != nil || msg == nil || msg.Content != "AB" {
		t.Fatalf("retry did not assemble message: %+v, %v", msg, err)
	}
	if msg, err := deliver(2, "second", "B"); err != nil || msg != nil {
		t.Fatalf("duplicate re-delivered: %v, %v", msg, err)
	}
	var n int64
	if err := DB.Model(&SMS{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("inbox count %d: %v", n, err)
	}
}
