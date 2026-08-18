package appcli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIProducesGoldenJSONForRepresentativeOperatingStates(t *testing.T) {
	tests := []struct {
		name       string
		monitoring string
		golden     string
	}{
		{"normal keeps current deployment", "../../fixtures/monitoring_normal.json", "../../testdata/golden/normal.json"},
		{"sustained overload scales out", "../../fixtures/monitoring_overloaded.json", "../../testdata/golden/overloaded.json"},
		{"sustained underutilization scales in", "../../fixtures/monitoring_underutilized.json", "../../testdata/golden/underutilized.json"},
		{"partial telemetry declares fallback", "../../fixtures/monitoring_partial.json", "../../testdata/golden/partial.json"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"--candidates", "../../fixtures/candidates.json",
				"--monitoring", test.monitoring,
				"--current", "../../fixtures/current_deployment.json",
			}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("Run() code = %d, stderr = %s", code, stderr.String())
			}
			want, err := os.ReadFile(test.golden)
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			if !bytes.Equal(stdout.Bytes(), want) {
				t.Fatalf("CLI output differs from %s", test.golden)
			}
		})
	}
}

func TestCLIRejectsUnknownJSONFieldWithStderrAndNonZeroExit(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--candidates", "../../fixtures/candidates.json",
		"--monitoring", "../../testdata/invalid/monitoring_unknown_field.json",
	}, &stdout, &stderr)
	if code == 0 || !strings.Contains(stderr.String(), "unknown field") || stdout.Len() != 0 {
		t.Fatalf("code/stdout/stderr = %d/%q/%q", code, stdout.String(), stderr.String())
	}
}

func TestCLIRejectsInvalidMonitoringSemanticsWithStderrAndNonZeroExit(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{"duplicate resource timestamp", "../../testdata/invalid/monitoring_duplicate_timestamp.json", "duplicate observation"},
		{"future timestamp", "../../testdata/invalid/monitoring_future_timestamp.json", "future observation"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"--candidates", "../../fixtures/candidates.json",
				"--monitoring", test.path,
			}, &stdout, &stderr)
			if code == 0 || !strings.Contains(stderr.String(), test.want) || stdout.Len() != 0 {
				t.Fatalf("code/stdout/stderr = %d/%q/%q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestCLIWritesRequestedOutputFileWithoutPrintingJSON(t *testing.T) {
	output := filepath.Join(t.TempDir(), "decision.json")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--candidates", "../../fixtures/candidates.json",
		"--monitoring", "../../fixtures/monitoring_normal.json",
		"--output", output,
	}, &stdout, &stderr)
	if code != 0 || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Fatalf("code/stdout/stderr = %d/%q/%q", code, stdout.String(), stderr.String())
	}
	data, err := os.ReadFile(output)
	if err != nil || !bytes.Contains(data, []byte(`"decision": "DEPLOY"`)) {
		t.Fatalf("output file error/content = %v/%s", err, data)
	}
}
