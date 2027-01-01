//go:build !linux

package collector

import "time"

const cgroupRoot = ""

type cgroupCPU struct{}

func (*cgroupCPU) sample(string, int, time.Time) (float64, bool) { return 0, false }
