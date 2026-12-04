package main

import (
	"time"
	// The zone database is carried in the binary, so the samples' zone is
	// found on a machine that has none installed.
	_ "time/tzdata"
)

// samplesZone is the zone the saved samples say their moments in. The read
// model says every moment in a sentence in the reader's zone with the zone
// named, and a standing read back is held to the sentences its records derive
// (readmodel.Attention.UnmarshalJSON), so the samples read back only in the
// zone they were written in. They were written in the operator's, Pacific
// time, and the server reads them there on every machine.
const samplesZone = "America/Los_Angeles"

func init() {
	zone, err := time.LoadLocation(samplesZone)
	if err != nil {
		panic("the samples' zone " + samplesZone + " cannot be loaded: " + err.Error())
	}
	time.Local = zone
}
