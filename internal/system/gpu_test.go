package system

import (
	"errors"
	"strings"
	"testing"
)

func TestParseNvidiaSMI(t *testing.T) {
	failed := errors.New("exit status")
	tests := []struct {
		name, output string
		err          error
		detected     bool
		vram         int
		problem      string
	}{
		{"one gpu", "12227", nil, true, 12, ""},
		{"largest of two", "8192\n24564\n", nil, true, 24, ""},
		{"driver mismatch", "Failed to initialize NVML: Driver/library version mismatch\nNVML library version: 595.112", failed, false, 0, "Failed to initialize NVML: Driver/library version mismatch"},
		{"failure without output", "", failed, false, 0, "exit status"},
		{"gpu failed to initialise", "No devices were found", failed, false, 0, "No devices were found"},
		{"no output", "", nil, false, 0, "nvidia-smi reported no GPU memory"},
		{"unified memory", "[N/A]", nil, false, 0, ""},
		{"unified memory, older driver", "[Not Supported]", nil, false, 0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseNvidiaSMI(GPUInfo{CommandInstalled: true}, tc.output, tc.err)
			if got.Detected != tc.detected || got.VRAMGB != tc.vram || got.Problem != tc.problem {
				t.Fatalf("got %+v", got)
			}
			if (got.Warning() != "") != (tc.problem != "") || !strings.Contains(got.Warning(), tc.problem) {
				t.Fatalf("Warning() = %q", got.Warning())
			}
		})
	}
}
