package collector

import "time"

// Counter tracking adapted from komari-agent (MIT, see THIRD_PARTY_NOTICES.md).

type nicBytes struct {
	Sent uint64 `json:"sent"`
	Recv uint64 `json:"recv"`
}

// reboundSamples is how many growing samples after a drop prove that the
// counter really restarted instead of dipping for a moment.
const reboundSamples = 30

// counterTrack turns a cumulative counter into increments. A drop (driver
// reload, interface re-created) counts as nothing, and if the counter then
// jumps back to its old level, that jump isn't traffic either.
type counterTrack struct {
	value   uint64
	rebound uint64 // level before the last drop, 0 when none is pending
	samples int
}

func (c *counterTrack) advance(cur uint64) uint64 {
	if cur < c.value {
		c.rebound, c.samples, c.value = max(c.rebound, c.value), 0, cur
		return 0
	}
	delta := cur - c.value
	c.value = cur
	switch {
	case c.rebound == 0 || delta == 0:
	case cur >= c.rebound:
		delta = cur - c.rebound
		c.rebound = 0
	default:
		if c.samples++; c.samples >= reboundSamples {
			c.rebound = 0
		}
	}
	return delta
}

type nicTrack struct{ sent, recv counterTrack }

func trackFrom(b nicBytes) *nicTrack {
	return &nicTrack{counterTrack{value: b.Sent}, counterTrack{value: b.Recv}}
}

func (t *nicTrack) advance(b nicBytes) (sent, recv uint64) {
	return t.sent.advance(b.Sent), t.recv.advance(b.Recv)
}

// maxClockSkew is how far wall time may outrun monotonic time before the
// machine must have been asleep in between.
const maxClockSkew = 15 * time.Second

// nicMeter measures bytes since the previous sample. Interfaces are tracked one
// by one, so one coming or going is never mistaken for traffic.
type nicMeter struct {
	tracks map[string]*nicTrack
	at     time.Time
}

func (m *nicMeter) advance(nics map[string]nicBytes, now time.Time) (sent, recv uint64) {
	asleep := !m.at.IsZero() && now.Round(0).Sub(m.at.Round(0))-now.Sub(m.at) > maxClockSkew
	m.at = now
	prev := m.tracks
	m.tracks = make(map[string]*nicTrack, len(nics))
	for name, b := range nics {
		t, ok := prev[name]
		if !ok {
			m.tracks[name] = trackFrom(b)
			continue
		}
		m.tracks[name] = t
		s, r := t.advance(b)
		if !asleep {
			sent += s
			recv += r
		}
	}
	return sent, recv
}
