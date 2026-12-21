package audio

import (
	"context"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
)

const (
	setVolumeScript = "/system/vendor/quasar/set_volume.sh"
	amixerBinary    = "/system/workdir/bin/amixer"
	amixerLibDir    = "/system/vendor/quasar/libs"
)

var amixerPctRe = regexp.MustCompile(`\[(\d+)%\]`)

// AirPlayDBToPercent maps AirPlay's [-30, 0] dB slider range (and <= -144 dB mute) to 0..100%.
func AirPlayDBToPercent(db float64) int {
	if db <= -144 {
		return 0
	}
	unit := min(1, max(0, (db+30)/30))
	return int(math.Round(unit * 100))
}

// PercentToAirPlayDB maps 0..100% hardware mixer level back to AirPlay dB.
func PercentToAirPlayDB(pct int) float64 {
	if pct <= 0 {
		return -144
	}
	if pct >= 100 {
		return 0
	}
	return -30 + (float64(pct)/100)*30
}

type systemVolume struct {
	mu      sync.Mutex
	lastPct int
	hasLast bool
	pending int
	queued  bool
	notify  chan struct{}
	read    func() (int, bool)
	apply   func(int) error
	logf    func(string, ...any)
}

func newSystemVolume(ctx context.Context, logf func(string, ...any)) *systemVolume {
	if _, err := os.Stat(setVolumeScript); err != nil {
		return nil
	}
	sv := &systemVolume{
		notify: make(chan struct{}, 1),
		read:   readSystemMasterPercent,
		apply:  applySystemMasterPercent,
		logf:   logf,
	}
	go sv.worker(ctx)
	return sv
}

func (sv *systemVolume) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-sv.notify:
			for {
				sv.mu.Lock()
				if !sv.queued {
					sv.mu.Unlock()
					break
				}
				pct := sv.pending
				sv.queued = false
				if sv.hasLast && sv.lastPct == pct {
					sv.mu.Unlock()
					continue
				}
				sv.lastPct = pct
				sv.hasLast = true
				sv.mu.Unlock()

				if err := sv.apply(pct); err != nil && sv.logf != nil {
					sv.logf("system volume %d%%: %v", pct, err)
				}
			}
		}
	}
}

func (sv *systemVolume) syncFromHardware() (float64, bool) {
	pct, ok := sv.read()
	if !ok {
		return 0, false
	}
	sv.mu.Lock()
	sv.lastPct = pct
	sv.hasLast = true
	sv.queued = false
	sv.mu.Unlock()
	return PercentToAirPlayDB(pct), true
}

func (sv *systemVolume) setFromAirPlay(db float64) {
	pct := AirPlayDBToPercent(db)
	sv.mu.Lock()
	if sv.hasLast && sv.lastPct == pct && !sv.queued {
		sv.mu.Unlock()
		return
	}
	sv.pending = pct
	sv.queued = true
	sv.mu.Unlock()
	select {
	case sv.notify <- struct{}{}:
	default:
	}
}

func readSystemMasterPercent() (int, bool) {
	bin, err := exec.LookPath("amixer")
	if err != nil {
		bin = amixerBinary
	}
	cmd := exec.Command(bin, "sget", "Master")
	if _, statErr := os.Stat(amixerLibDir); statErr == nil {
		cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+amixerLibDir)
	}
	out, err := cmd.Output()
	if err != nil {
		return 0, false
	}
	m := amixerPctRe.FindSubmatch(out)
	if len(m) < 2 {
		return 0, false
	}
	pct, err := strconv.Atoi(string(m[1]))
	if err != nil {
		return 0, false
	}
	return min(100, max(0, pct)), true
}

func applySystemMasterPercent(pct int) error {
	pct = min(100, max(0, pct))
	return exec.Command(setVolumeScript, strconv.Itoa(pct)).Run()
}
