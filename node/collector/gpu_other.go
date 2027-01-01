//go:build !linux

package collector

import "strings"

func sysfsGPUStat(string) GPUStat { return GPUStat{} }

// chipsetModels reads the cards out of macOS's `system_profiler
// SPDisplaysDataType`.
func chipsetModels(out string) []gpuCard {
	var cards []gpuCard
	for line := range strings.Lines(out) {
		name, ok := strings.CutPrefix(strings.TrimSpace(line), "Chipset Model:")
		if ok && len(cards) < maxGPUs {
			cards = append(cards, gpuCard{name: truncateUTF8(strings.TrimSpace(name), maxGPUNameBytes)})
		}
	}
	return cards
}
