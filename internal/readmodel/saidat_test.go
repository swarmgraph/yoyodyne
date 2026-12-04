package readmodel

import "time"

// saidAt is a moment written as RFC 3339 said the way every sentence says one:
// in the local zone with the zone named (localMoment).
func saidAt(stamp string) string {
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		panic(err)
	}
	return localMoment(at)
}
