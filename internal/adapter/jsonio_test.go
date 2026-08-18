package adapter

import (
	"strings"
	"testing"

	"ai-mcmp-b-agent/internal/domain"
)

func TestDecodeStrictRejectsUnknownFieldsAtNestedLevels(t *testing.T) {
	input := `{
      "schemaVersion":"1.0",
      "observedAt":"2026-08-14T10:00:00+09:00",
      "windowSeconds":300,
      "profiles":[{"resourceId":"vm-a","sampleCount":1,"stale":false,"surprise":1}]
    }`
	_, err := DecodeStrict[domain.MonitoringSnapshot](strings.NewReader(input))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("DecodeStrict() error = %v, want unknown field error", err)
	}
}

func TestDecodeStrictRejectsMultipleTopLevelJSONValues(t *testing.T) {
	_, err := DecodeStrict[domain.CurrentDeployment](strings.NewReader(`{} {}`))
	if err == nil || !strings.Contains(err.Error(), "multiple top-level") {
		t.Fatalf("DecodeStrict() error = %v, want multiple top-level error", err)
	}
}

func TestDecodeStrictRequiresExactPropertyCasingForEveryInputContract(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		decode func(string) error
	}{
		{
			"candidates top level",
			`{"SchemaVersion":"1.0"}`,
			func(input string) error {
				_, err := DecodeStrict[domain.FeasibleCandidateSet](strings.NewReader(input))
				return err
			},
		},
		{
			"candidates nested requirement",
			`{"requirement":{"WorkloadType":"INFERENCE"}}`,
			func(input string) error {
				_, err := DecodeStrict[domain.FeasibleCandidateSet](strings.NewReader(input))
				return err
			},
		},
		{
			"monitoring profile",
			`{"profiles":[{"ResourceId":"vm-a"}]}`,
			func(input string) error {
				_, err := DecodeStrict[domain.MonitoringSnapshot](strings.NewReader(input))
				return err
			},
		},
		{
			"monitoring history embedded profile",
			`{"history":[{"GPUUtilization":0.5}]}`,
			func(input string) error {
				_, err := DecodeStrict[domain.MonitoringSnapshot](strings.NewReader(input))
				return err
			},
		},
		{
			"current deployment",
			`{"DeployedResourceId":"vm-a"}`,
			func(input string) error {
				_, err := DecodeStrict[domain.CurrentDeployment](strings.NewReader(input))
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.decode(test.input)
			if err == nil || !strings.Contains(err.Error(), "case-sensitive") {
				t.Fatalf("DecodeStrict() error = %v, want exact-casing error", err)
			}
		})
	}
}

func TestDecodeStrictAcceptsCanonicalPropertyCasingForEveryInputContract(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		decode func(string) error
	}{
		{
			"candidates",
			`{"schemaVersion":"1.0","requirement":{"workloadType":"INFERENCE"},"candidates":[{"resourceId":"vm-a"}]}`,
			func(input string) error {
				_, err := DecodeStrict[domain.FeasibleCandidateSet](strings.NewReader(input))
				return err
			},
		},
		{
			"monitoring",
			`{"schemaVersion":"1.0","profiles":[{"resourceId":"vm-a","gpuUtilization":0.5}],"history":[{"resourceId":"vm-a","observedAt":"2026-08-14T09:55:00Z"}]}`,
			func(input string) error {
				_, err := DecodeStrict[domain.MonitoringSnapshot](strings.NewReader(input))
				return err
			},
		},
		{
			"current deployment",
			`{"schemaVersion":"1.0","deployedResourceId":"vm-a","replicaCount":1}`,
			func(input string) error {
				_, err := DecodeStrict[domain.CurrentDeployment](strings.NewReader(input))
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.decode(test.input); err != nil {
				t.Fatalf("DecodeStrict() error = %v", err)
			}
		})
	}
}
