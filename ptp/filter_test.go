package ptp

import (
	"testing"
	"time"
)

func TestFilterMeasurementRejectsDelaySpikesAndDampsLargeSteps(t *testing.T) {
	s := &Server{}

	// Initial measurement before timing is established passes through unmodified.
	offset, ok := s.filterMeasurement(&MeasurementResult{
		Delay:  5 * time.Millisecond,
		Offset: 500 * time.Millisecond,
	})
	if !ok || offset != 500*time.Millisecond {
		t.Fatalf("initial measurement = (%v, %v), want (500ms, true)", offset, ok)
	}
	s.hasTiming = true

	// Wi-Fi power-save delay spike (> 40ms dynamic limit and > 80ms cap) is ignored.
	if offset, ok := s.filterMeasurement(&MeasurementResult{
		Delay:  750 * time.Millisecond,
		Offset: -700 * time.Millisecond,
	}); ok {
		t.Fatalf("expected delay spike to be ignored, got offset=%v", offset)
	}

	// Negative invalid delay is also ignored.
	if offset, ok := s.filterMeasurement(&MeasurementResult{
		Delay:  -50 * time.Millisecond,
		Offset: 100 * time.Millisecond,
	}); ok {
		t.Fatalf("expected negative delay to be ignored, got offset=%v", offset)
	}

	// Small jitter within threshold passes directly.
	offset, ok = s.filterMeasurement(&MeasurementResult{
		Delay:  6 * time.Millisecond,
		Offset: 3 * time.Millisecond,
	})
	if !ok || offset != 3*time.Millisecond {
		t.Fatalf("small offset = (%v, %v), want (3ms, true)", offset, ok)
	}

	// Larger valid offset is damped and capped at maxPTPStep.
	offset, ok = s.filterMeasurement(&MeasurementResult{
		Delay:  8 * time.Millisecond,
		Offset: 100 * time.Millisecond,
	})
	if !ok || offset != maxPTPStep {
		t.Fatalf("damped large offset = (%v, %v), want (%v, true)", offset, ok, maxPTPStep)
	}
}
