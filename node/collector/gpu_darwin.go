//go:build darwin

package collector

func detectGPUs() []gpuCard {
	return chipsetModels(runCommand("system_profiler", "SPDisplaysDataType"))
}
