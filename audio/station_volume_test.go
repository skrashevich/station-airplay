package audio

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/skrashevich/station-airplay/codec"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLunaVolumeValidation(t *testing.T) {
	for _, body := range []string{`{}`, `{"percent":101}`, `{"percent":null}`, `broken`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		v, _ := NewLunaVolume(server.URL)
		if _, err := v.Get(t.Context()); err == nil {
			t.Fatalf("accepted %s", body)
		}
		server.Close()
	}
}

type testStationVolume struct {
	percent, writes int
	fail            bool
}

func (v *testStationVolume) Get(context.Context) (int, error) {
	if v.fail {
		return 0, fmt.Errorf("offline")
	}
	return v.percent, nil
}
func (v *testStationVolume) Set(_ context.Context, n int) (int, error) {
	if v.fail {
		return 0, fmt.Errorf("offline")
	}
	v.writes++
	v.percent = ((n + 2) / 5) * 5
	return v.percent, nil
}
func TestSharedStationVolume(t *testing.T) {
	v := &testStationVolume{percent: 15}
	p := NewPlayer(t.Context(), nil, codec.OutputOptions{})
	p.StationVolume = v
	if err := p.RefreshStationVolume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p.Volume() != PercentToDB(15) || p.Gain() != 1 {
		t.Fatal("initial volume must use native mixer only")
	}
	owner, other := &Server{}, &Server{}
	p.owner = owner
	if p.SetVolumeFor(other, 0) || v.writes != 0 {
		t.Fatal("non-owner changed station volume")
	}
	if !p.SetVolumeFor(owner, PercentToDB(23)) || v.percent != 25 || p.Volume() != PercentToDB(25) || p.Gain() != 1 {
		t.Fatal("quantized level not applied")
	}
	notifications := 0
	owner.NotifyVolume = func(_ context.Context, db float64) error {
		notifications++
		if db != PercentToDB(v.percent) {
			t.Fatal("stale notification")
		}
		return nil
	}
	p.RefreshStationVolume(t.Context())
	p.RefreshStationVolume(t.Context())
	if notifications != 1 {
		t.Fatal("initial sender notification or feedback suppression failed")
	}
	v.percent = 35
	p.RefreshStationVolume(t.Context())
	if notifications != 2 || p.Volume() != PercentToDB(35) {
		t.Fatal("station change not synchronized")
	}
	v.fail = true
	if p.SetVolumeFor(owner, 0) || p.Volume() != PercentToDB(35) {
		t.Fatal("failure committed volume")
	}
}
func TestAirPlayStationScale(t *testing.T) {
	for _, n := range []int{0, 5, 15, 50, 100} {
		if DBToPercent(PercentToDB(n)) != n {
			t.Fatal(n)
		}
	}
	if DBToPercent(-144) != 0 || DBToPercent(-60) != 0 {
		t.Fatal("mute conversion")
	}
}

func TestLunaVolumeHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/volume/get":
			fmt.Fprint(w, `{"percent":15}`)
		case "/api/volume/set":
			if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("invalid write request")
			}
			var b struct {
				Percent int `json:"percent"`
			}
			if err := json.NewDecoder(r.Body).Decode(&b); err != nil || b.Percent != 23 {
				t.Error("wrong requested level")
			}
			fmt.Fprint(w, `{"percent":25}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	v, _ := NewLunaVolume(server.URL)
	if n, err := v.Get(t.Context()); err != nil || n != 15 {
		t.Fatal(n, err)
	}
	if n, err := v.Set(t.Context(), 23); err != nil || n != 25 {
		t.Fatal(n, err)
	}
}
