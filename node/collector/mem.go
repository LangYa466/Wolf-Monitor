package collector

// memUsage splits memory into used, cache the kernel can drop, and the rest.
type memUsage struct{ total, used, cache uint64 }

func (m memUsage) percent() float64 {
	if m.total == 0 {
		return 0
	}
	return round2(float64(m.used) / float64(m.total) * 100)
}
