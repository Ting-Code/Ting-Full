package claw

import (
	"testing"
	"time"
)

func TestDeduperKeepsFirst(t *testing.T) {
	d := newDeduper(time.Minute)
	now := time.Now()
	if !d.First("om_1", now) || d.First("om_1", now.Add(time.Second)) {
		t.Fatal("duplicate should be dropped")
	}
	if !d.First("om_1", now.Add(time.Minute)) {
		t.Fatal("expired id should pass again")
	}
	if d.First("", now) {
		t.Fatal("empty id")
	}
}
