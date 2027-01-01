package collector

type memUsage struct{ total, used uint64 }

func (m memUsage) percent() float64 {
	if m.total == 0 {
		return 0
	}
	return round2(float64(m.used) / float64(m.total) * 100)
}
