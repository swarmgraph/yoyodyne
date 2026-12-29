package execution

import "testing"

func TestLinuxMemoryIsShortUnderATwentiethAvailable(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]bool{
		"MemTotal: 1000 kB\nMemAvailable: 49 kB\n": true,
		"MemTotal: 1000 kB\nMemAvailable: 50 kB\n": false,
		"MemTotal: 1000 kB\nMemFree: 1 kB\n":       false,
		"":                                         false,
	} {
		if got := linuxMemoryShort(text); got != want {
			t.Errorf("linuxMemoryShort(%q) = %t, want %t", text, got, want)
		}
	}
}
