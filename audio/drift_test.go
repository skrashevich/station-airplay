package audio

import (
	"encoding/binary"
	"testing"
)

func TestDropQuietestSampleRemovesSmoothestPoint(t *testing.T) {
	// 5 stereo samples: sample 2 sits between identical values (100, 100), so delta=0.
	vals := [][2]int16{
		{0, 0},
		{100, -100},
		{105, -105},
		{100, -100},
		{1000, -1000},
	}
	pcm := make([]byte, len(vals)*4)
	for i, lr := range vals {
		binary.LittleEndian.PutUint16(pcm[i*4:], uint16(lr[0]))
		binary.LittleEndian.PutUint16(pcm[i*4+2:], uint16(lr[1]))
	}
	out := dropQuietestSample(pcm)
	if len(out) != (len(vals)-1)*4 {
		t.Fatalf("len(out) = %d, want %d", len(out), (len(vals)-1)*4)
	}
	got2 := int16(binary.LittleEndian.Uint16(out[2*4:]))
	if got2 != 100 {
		t.Fatalf("expected sample 2 (105) to be removed leaving 100, got %d", got2)
	}
}
