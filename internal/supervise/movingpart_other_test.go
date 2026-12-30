//go:build !(darwin || linux)

package supervise

const movingPartVariable = "YOYODYNE_SUPERVISE_TEST_MOVING_PART"

func movingPart(string) int { return 2 }
