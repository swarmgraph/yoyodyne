//go:build !darwin && !linux

package execution

func memoryShort() bool { return false }

func userProcessLimit() int { return 0 }
