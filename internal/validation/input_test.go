package validation

import (
	"strings"
	"testing"
	"time"

	"ai-mcmp-b-agent/internal/adapter"
	"ai-mcmp-b-agent/internal/domain"
)

func TestCandidateValidationRejectsDuplicateResourceIDs(t *testing.T) {
	input := loadFixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	input.Candidates = append(input.Candidates, input.Candidates[0])
	if err := CandidateSet(input); err == nil || !strings.Contains(err.Error(), "duplicate resourceId") {
		t.Fatalf("CandidateSet() error = %v, want duplicate resourceId", err)
	}
}

func TestCandidateValidationRejectsUnsupportedVersionWorkloadAndObjective(t *testing.T) {
	base := loadFixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	tests := []struct {
		name   string
		mutate func(*domain.FeasibleCandidateSet)
		want   string
	}{
		{"schema version", func(value *domain.FeasibleCandidateSet) { value.SchemaVersion = "9.9" }, "unsupported version"},
		{"workload", func(value *domain.FeasibleCandidateSet) { value.Requirement.WorkloadType = "TRAINING" }, "unsupported workload"},
		{"objective", func(value *domain.FeasibleCandidateSet) { value.Requirement.Objective = "FASTEST" }, "unsupported objective"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := base
			test.mutate(&value)
			if err := CandidateSet(value); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("CandidateSet() error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestMonitoringValidationRejectsDuplicateResourceTimestamp(t *testing.T) {
	input := loadFixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_overloaded.json")
	input.History = append(input.History, input.History[0])
	if err := Monitoring(input); err == nil || !strings.Contains(err.Error(), "duplicate observation") {
		t.Fatalf("Monitoring() error = %v, want duplicate observation", err)
	}
}

func TestMonitoringValidationRejectsFutureObservation(t *testing.T) {
	input := loadFixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_overloaded.json")
	input.History[0].ObservedAt = input.ObservedAt.Add(time.Second)
	if err := Monitoring(input); err == nil || !strings.Contains(err.Error(), "future observation") {
		t.Fatalf("Monitoring() error = %v, want future observation", err)
	}
}

func TestMonitoringValidationAllowsPartialMetricsButRequiresCoreMetadata(t *testing.T) {
	input := loadFixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_partial.json")
	if err := Monitoring(input); err != nil {
		t.Fatalf("Monitoring(partial) error = %v", err)
	}
	input.Profiles[0].SampleCount = nil
	if err := Monitoring(input); err == nil || !strings.Contains(err.Error(), "sampleCount") {
		t.Fatalf("Monitoring(missing sampleCount) error = %v", err)
	}
}

func TestCurrentDeploymentValidationRejectsFutureScalingTimestamp(t *testing.T) {
	current := loadFixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	reference := mustParseTime(t, "2026-08-14T10:00:00+09:00")
	future := reference.Add(time.Second)
	current.LastScaledAt = &future
	if err := CurrentDeployment(&current, reference); err == nil || !strings.Contains(err.Error(), "future timestamp") {
		t.Fatalf("CurrentDeployment() error = %v, want future timestamp", err)
	}
}

func TestMonitoringValidationEnforcesNumericGuardrails(t *testing.T) {
	base := loadFixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_normal.json")
	tests := []struct {
		name    string
		mutate  func(*domain.MonitoringSnapshot)
		wantErr bool
	}{
		{
			"maximum window accepted",
			func(value *domain.MonitoringSnapshot) {
				maximum := domain.MaxMonitoringWindowSeconds
				value.WindowSeconds = &maximum
			},
			false,
		},
		{
			"window above maximum rejected",
			func(value *domain.MonitoringSnapshot) {
				above := domain.MaxMonitoringWindowSeconds + 1
				value.WindowSeconds = &above
			},
			true,
		},
		{
			"maximum sample count accepted",
			func(value *domain.MonitoringSnapshot) {
				maximum := domain.MaxMonitoringSampleCount
				value.Profiles[0].SampleCount = &maximum
			},
			false,
		},
		{
			"sample count above maximum rejected",
			func(value *domain.MonitoringSnapshot) {
				above := domain.MaxMonitoringSampleCount + 1
				value.Profiles[0].SampleCount = &above
			},
			true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := base
			value.Profiles = append([]domain.MonitoringProfile(nil), base.Profiles...)
			test.mutate(&value)
			err := Monitoring(value)
			if test.wantErr && err == nil {
				t.Fatal("Monitoring() accepted a value above its numeric guardrail")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("Monitoring() error = %v", err)
			}
		})
	}
}

func loadFixture[T any](t *testing.T, path string) T {
	t.Helper()
	value, err := adapter.DecodeFile[T](path)
	if err != nil {
		t.Fatalf("DecodeFile(%s) error = %v", path, err)
	}
	return value
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()
	result, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
