package airplay

import (
	"strings"
	"testing"
)

func TestPulseMonitorUsesSystemClock(t *testing.T) {
	args := strings.Join(pulseMonitorSourceArgs("example.monitor"), " ")
	for _, property := range []string{"device=example.monitor", "provide-clock=false", "do-timestamp=true", "slave-method=re-timestamp"} {
		if !strings.Contains(args, property) {
			t.Fatalf("missing %s in %s", property, args)
		}
	}
}
