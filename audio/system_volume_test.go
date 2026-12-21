package audio

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestAirPlayVolumePercentConversion(t *testing.T) {
	cases := []struct {
		db  float64
		pct int
	}{
		{-144, 0},
		{-30, 0},
		{-15, 50},
		{0, 100},
	}
	for _, tc := range cases {
		if got := AirPlayDBToPercent(tc.db); got != tc.pct {
			t.Fatalf("AirPlayDBToPercent(%v) = %d, want %d", tc.db, got, tc.pct)
		}
	}
	if got := PercentToAirPlayDB(0); got != -144 {
		t.Fatalf("PercentToAirPlayDB(0) = %v, want -144", got)
	}
	if got := PercentToAirPlayDB(50); math.Abs(got-(-15)) > 1e-9 {
		t.Fatalf("PercentToAirPlayDB(50) = %v, want -15", got)
	}
	if got := PercentToAirPlayDB(100); got != 0 {
		t.Fatalf("PercentToAirPlayDB(100) = %v, want 0", got)
	}
}

func TestSystemVolumeSyncAndCoalesce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	applied := make(chan int, 4)
	sv := &systemVolume{
		notify: make(chan struct{}, 1),
		read:   func() (int, bool) { return 69, true },
		apply: func(pct int) error {
			applied <- pct
			return nil
		},
	}
	go sv.worker(ctx)

	db, ok := sv.syncFromHardware()
	if !ok || math.Abs(db-(-9.3)) > 1e-9 {
		t.Fatalf("syncFromHardware = (%v, %v), want (-9.3, true)", db, ok)
	}

	// Same level should not trigger apply.
	sv.setFromAirPlay(-9.3)
	select {
	case v := <-applied:
		t.Fatalf("unexpected apply for unchanged volume: %d", v)
	case <-time.After(30 * time.Millisecond):
	}

	// New level should trigger apply.
	sv.setFromAirPlay(0)
	select {
	case v := <-applied:
		if v != 100 {
			t.Fatalf("applied = %d, want 100", v)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for apply(100)")
	}
}
