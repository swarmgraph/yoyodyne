package main

import (
	"os"
	"runtime/pprof"
)

func init() {
	if path := os.Getenv("YOYO_SCRATCH_CPUPROFILE"); path != "" {
		f, _ := os.Create(path)
		pprof.StartCPUProfile(f)
		exitHook = func() { pprof.StopCPUProfile(); f.Close() }
	}
}
