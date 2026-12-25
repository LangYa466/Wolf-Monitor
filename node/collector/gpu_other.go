//go:build !linux

package collector

func detectGPUs() []GPU { return nil }
