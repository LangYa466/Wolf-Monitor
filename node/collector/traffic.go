package collector

import (
	"encoding/json"
	"log"
	"os"
	"time"
)

const trafficSaveInterval = 10 * time.Minute

// bootTimeSlack absorbs clock steps when comparing boot times.
const bootTimeSlack = 30

// trafficMeter totals traffic since a monthly reset day. The raw counters are
// saved next to the totals: after a restart the gap is caught up, and after a
// reboot only what followed the last save is lost.
type trafficMeter struct {
	path   string
	day    int
	state  trafficState
	tracks map[string]*nicTrack
	// fromZero: the machine rebooted since the save, so everything the
	// counters hold is new.
	fromZero bool
	savedAt  time.Time
	failed   bool
}

type trafficState struct {
	Since    int64               `json:"since"` // unix seconds, start of the period
	BootTime uint64              `json:"bootTime"`
	Sent     uint64              `json:"sent"`
	Recv     uint64              `json:"recv"`
	NICs     map[string]nicBytes `json:"nics"`
}

func openTrafficMeter(path string, day int, bootTime uint64, now time.Time) *trafficMeter {
	t := &trafficMeter{path: path, day: day, tracks: map[string]*nicTrack{}, savedAt: now}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &t.state)
	}
	switch {
	case err != nil:
		if !os.IsNotExist(err) {
			log.Printf("[traffic] starting over, saved totals unreadable: %v", err)
		}
		t.state = trafficState{}
	case bootTime > t.state.BootTime+bootTimeSlack:
		t.fromZero = true
	default:
		for name, b := range t.state.NICs {
			t.tracks[name] = trackFrom(b)
		}
	}
	t.state.BootTime = bootTime
	return t
}

// advance adds the traffic since the last call and returns the period's totals.
func (t *trafficMeter) advance(nics map[string]nicBytes, now time.Time) (sent, recv uint64) {
	if since := lastReset(t.day, now).Unix(); since > t.state.Since {
		t.state.Since, t.state.Sent, t.state.Recv = since, 0, 0
	}
	for name, b := range nics {
		track, ok := t.tracks[name]
		if !ok {
			track = trackFrom(b)
			if t.fromZero {
				track = trackFrom(nicBytes{})
			}
			t.tracks[name] = track
		}
		s, r := track.advance(b)
		t.state.Sent += s
		t.state.Recv += r
	}
	t.fromZero = false
	if now.Sub(t.savedAt) >= trafficSaveInterval {
		t.save(now)
	}
	return t.state.Sent, t.state.Recv
}

func (t *trafficMeter) save(now time.Time) {
	t.savedAt = now
	t.state.NICs = make(map[string]nicBytes, len(t.tracks))
	for name, track := range t.tracks {
		t.state.NICs[name] = nicBytes{Sent: track.sent.value, Recv: track.recv.value}
	}
	b, err := json.Marshal(t.state)
	if err == nil {
		tmp := t.path + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, t.path)
		}
	}
	if err != nil && !t.failed {
		log.Printf("[traffic] monthly totals will not survive a restart: %v", err)
	}
	t.failed = err != nil
}

// lastReset is the most recent reset at or before now. Months without that day
// reset on the 1st of the next one.
func lastReset(day int, now time.Time) time.Time {
	reset := func(month time.Month) time.Time {
		first := time.Date(now.Year(), month, 1, 0, 0, 0, 0, now.Location())
		if t := first.AddDate(0, 0, day-1); t.Month() == first.Month() {
			return t
		}
		return first.AddDate(0, 1, 0)
	}
	if t := reset(now.Month()); !t.After(now) {
		return t
	}
	return reset(now.Month() - 1)
}
