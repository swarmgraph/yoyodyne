package dashboard

import (
	"os"
	"testing"
	"time"
	// The zone database is carried in the test binary, so the samples' zone is
	// found on a machine that has none installed.
	_ "time/tzdata"
)

// samplesZone is the zone the saved samples under testdata/fixtures say their
// moments in. The read model says every moment in a sentence in the reader's
// zone with the zone named, and a standing read back is held to the sentences
// its records derive (readmodel.Attention.UnmarshalJSON), so these tests read
// the samples in the zone they were written in, the operator's, whatever the
// machine's own zone is. The sample server does the same (fixtureserver's
// zone.go).
const samplesZone = "America/Los_Angeles"

func TestMain(m *testing.M) {
	zone, err := time.LoadLocation(samplesZone)
	if err != nil {
		panic("the samples' zone " + samplesZone + " cannot be loaded: " + err.Error())
	}
	time.Local = zone
	os.Exit(m.Run())
}
