package main

import (
	"os"
	"runtime/pprof"
)

func init() {
	if path := os.Getenv("YOYO_TMP_CPUPROFILE"); path != "" {
		f, _ := os.Create(path)
		pprof.StartCPUProfile(f)
		profileStop = func() { pprof.StopCPUProfile(); f.Close() }
	}
}
