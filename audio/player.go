// The shared player grants one session ownership; it never writes global ALSA controls.
package audio

import (
	"context"
	"fmt"
	"github.com/skrashevich/station-airplay/codec"
	"github.com/skrashevich/station-airplay/ptp"
	"log"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type Player struct {
	Logger      *log.Logger
	Context     context.Context
	Output      codec.OutputOptions
	Clock       *ptp.VirtualClock
	OutputDelay time.Duration
	BindIP      string
	Timing      *ptp.Server
	mu          sync.Mutex
	owner       *Server
	claimID     uint64
	gain        atomic.Uint64
	volume      atomic.Uint64
	systemVol   *systemVolume
}

func NewPlayer(ctx context.Context, clock *ptp.VirtualClock, opts codec.OutputOptions) *Player {
	return NewPlayerWithSystemVolume(ctx, clock, opts, true)
}

// NewPlayerWithSystemVolume creates a shared Player and optionally enables
// bidirectional synchronization with the speaker's system master volume.
func NewPlayerWithSystemVolume(ctx context.Context, clock *ptp.VirtualClock, opts codec.OutputOptions, systemVolume bool) *Player {
	p := &Player{Logger: log.Default(), Context: ctx, Clock: clock, Output: opts, OutputDelay: 100 * time.Millisecond}
	if systemVolume {
		p.systemVol = newSystemVolume(ctx, p.Logf)
	}
	if !p.SyncSystemVolume() {
		p.SetVolume(-20)
	}
	return p
}
func (p *Player) claim(s *Server) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owner != nil && p.owner != s {
		return fmt.Errorf("another sender owns audio")
	}
	if p.owner != s {
		p.claimID++
		p.owner = s
	}
	if p.Timing != nil {
		p.Timing.Bind(s, []net.IP{s.PeerIP})
	}
	return nil
}
func (p *Player) release(s *Server) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owner == s {
		if p.Timing != nil {
			p.Timing.Clear(s)
		}
		p.owner = nil
	}
}
func (p *Player) InitVolume(db float64) {
	if p.SyncSystemVolume() {
		return
	}
	p.SetVolume(db)
}

func (p *Player) SyncSystemVolume() bool {
	if p.systemVol == nil {
		return false
	}
	db, ok := p.systemVol.syncFromHardware()
	if !ok {
		return false
	}
	p.volume.Store(math.Float64bits(db))
	gain := 1.0
	if db <= -144 {
		gain = 0
	}
	p.gain.Store(math.Float64bits(gain))
	return true
}

func (p *Player) SetVolume(db float64) {
	p.volume.Store(math.Float64bits(db))
	if p.systemVol != nil {
		gain := 1.0
		if db <= -144 {
			gain = 0
		}
		p.gain.Store(math.Float64bits(gain))
		p.systemVol.setFromAirPlay(db)
		return
	}
	p.gain.Store(math.Float64bits(codec.LinearVolume(db)))
}
func (p *Player) Gain() float64 { return math.Float64frombits(p.gain.Load()) }

func (p *Player) Volume() float64 { return math.Float64frombits(p.volume.Load()) }

// Current returns the sender that owns this player's audio, if any.
func (p *Player) Current() *Server {
	owner, _ := p.Ownership()
	return owner
}

// Ownership returns the audio owner and its claim generation together. Releasing
// audio keeps the generation, so control may survive a partial teardown. A later
// claim advances it even when that sender releases audio before the next query.
func (p *Player) Ownership() (*Server, uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.owner, p.claimID
}

func (p *Player) PlaybackState() (connected, playing bool) {
	s := p.Current()
	if s == nil {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	connected = s.started && s.ctx.Err() == nil
	return connected, connected && s.playing
}

func (p *Player) SetVolumeFor(s *Server, db float64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owner != s {
		return false
	}
	p.SetVolume(db)
	return true
}
func (p *Player) SetTimingPeers(s *Server, peers []net.IP, id uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owner == s && p.Timing != nil {
		p.Timing.SetPeers(s, peers, id)
	}
}

func (p *Player) Logf(format string, args ...any) {
	logger := p.Logger
	if logger == nil {
		logger = log.Default()
	}
	logger.Printf(format, args...)
}
