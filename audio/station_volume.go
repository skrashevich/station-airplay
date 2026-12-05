package audio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// VolumeControl owns the station's logical volume. Set returns the actual,
// possibly quantized level confirmed by the station.
type VolumeControl interface {
	Get(context.Context) (int, error)
	Set(context.Context, int) (int, error)
}

type LunaVolume struct {
	base   string
	client *http.Client
}

func NewLunaVolume(base string) (*LunaVolume, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("invalid station volume URL")
	}
	return &LunaVolume{strings.TrimRight(base, "/"), &http.Client{Timeout: 1500 * time.Millisecond}}, nil
}
func (v *LunaVolume) Get(ctx context.Context) (int, error) {
	return v.request(ctx, http.MethodGet, "/api/volume/get", nil)
}
func (v *LunaVolume) Set(ctx context.Context, percent int) (int, error) {
	b, _ := json.Marshal(map[string]int{"percent": percent})
	return v.request(ctx, http.MethodPost, "/api/volume/set", b)
}
func (v *LunaVolume) request(ctx context.Context, method, path string, body []byte) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, v.base+path, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := v.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("Luna volume HTTP %d", res.StatusCode)
	}
	var value struct {
		Percent *int `json:"percent"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&value); err != nil {
		return 0, err
	}
	if value.Percent == nil || *value.Percent < 0 || *value.Percent > 100 {
		return 0, fmt.Errorf("invalid Luna volume response")
	}
	return *value.Percent, nil
}

// AirPlay sliders use -30..0 dB for 0..100%; -144 denotes mute.
func DBToPercent(db float64) int { return int(math.Round(min(100, max(0, (db+30)*100/30)))) }
func PercentToDB(percent int) float64 {
	if percent <= 0 {
		return -144
	}
	return float64(percent)*30/100 - 30
}
func (p *Player) setStationPercent(percent int) {
	p.volume.Store(math.Float64bits(PercentToDB(percent)))
	// The station applies gain once, through its native mixer. Never multiply
	// that gain by a second software attenuation in the receiver.
	p.gain.Store(math.Float64bits(1))
}
func (p *Player) RefreshStationVolume(ctx context.Context) error {
	p.mu.Lock()
	if p.StationVolume == nil {
		p.mu.Unlock()
		return nil
	}
	percent, err := p.StationVolume.Get(ctx)
	if err != nil {
		p.mu.Unlock()
		return err
	}
	p.setStationPercent(percent)
	db := p.Volume()
	owner := p.owner
	changed := owner != p.stationNotified || db != p.stationNotifiedDB
	p.mu.Unlock()
	if owner != nil && owner.NotifyVolume != nil && changed {
		notifyCtx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if err := owner.NotifyVolume(notifyCtx, db); err != nil {
			return err
		}
		p.mu.Lock()
		p.stationNotified, p.stationNotifiedDB = owner, db
		p.mu.Unlock()
	}
	return nil
}
