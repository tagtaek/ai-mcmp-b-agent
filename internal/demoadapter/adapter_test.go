package demoadapter

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-mcmp-b-agent/internal/acontract"
	"ai-mcmp-b-agent/internal/domain"
)

var demoObservedAt = time.Date(2026, 8, 14, 1, 0, 0, 0, time.UTC)

func TestAdaptActualAFixtureMapsDemoContract(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-candidates.json", "a-response-candidates.json")
	result, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err != nil {
		t.Fatalf("Adapt() error = %v", err)
	}

	if result.CandidateSet.RequestID != "profile-001" {
		t.Errorf("requestId = %q", result.CandidateSet.RequestID)
	}
	if result.CandidateSet.Requirement.WorkloadType != domain.WorkloadInference {
		t.Errorf("workloadType = %q", result.CandidateSet.Requirement.WorkloadType)
	}
	if result.CandidateSet.Requirement.Objective != domain.ObjectiveBalanced {
		t.Errorf("objective = %q", result.CandidateSet.Requirement.Objective)
	}
	if len(result.CandidateSet.Candidates) != 1 {
		t.Fatalf("candidate count = %d", len(result.CandidateSet.Candidates))
	}
	candidate := result.CandidateSet.Candidates[0]
	if candidate.ResourceID != "aws+us-east-1+g7.2xlarge" {
		t.Errorf("resourceId = %q", candidate.ResourceID)
	}
	assertFloat(t, "cpuHeadroom", candidate.StaticFeatures.CPUHeadroom, 0)
	assertFloat(t, "memoryHeadroom", candidate.StaticFeatures.MemoryHeadroom, 0)
	assertFloat(t, "gpuCompatibility", candidate.StaticFeatures.GPUCompatibility, 1)
	assertFloat(t, "overProvisioning", candidate.StaticFeatures.OverProvisioning, DemoDefaultOverProvisioning)
	assertFloat(t, "minGpuMemoryGb per device", result.CandidateSet.Requirement.HardConstraints.MinGPUMemoryGB, 24)
	assertFloat(t, "total GPU memory", candidate.Resource.GPUMemoryTotalGB, 32)
	assertFloat(t, "converted max hourly cost", result.CandidateSet.Requirement.ServiceObjective.MaxHourlyCost, 2.2222)
	if len(result.Monitoring.Profiles) != 0 {
		t.Fatalf("A datasheet monitoring leaked into B profiles: %+v", result.Monitoring.Profiles)
	}
	for _, warning := range []string{WarningObjectiveDefaulted, WarningOverProvisioningDefaulted, WarningADatasheetIgnored, WarningStaticFallback} {
		if !contains(result.Warnings, warning) {
			t.Errorf("warnings %v do not contain %q", result.Warnings, warning)
		}
	}
}

func TestNormalizedHeadroomFormulaAndClamp(t *testing.T) {
	tests := []struct {
		name     string
		total    float64
		required float64
		want     float64
	}{
		{"equal", 8, 8, 0},
		{"half spare", 16, 8, 0.5},
		{"negative clamps to zero", 4, 8, 0},
		{"above one clamps to one", 8, -8, 1},
		{"zero total is safe", 0, 0, 0},
		{"non-finite is safe", math.Inf(1), 1, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizedHeadroom(test.total, test.required); got != test.want {
				t.Fatalf("normalizedHeadroom(%v, %v) = %v, want %v", test.total, test.required, got, test.want)
			}
		})
	}
}

func TestAdaptComputesCPUAndMemoryHeadroom(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-candidates.json", "a-response-candidates.json")
	*report.Candidates[0].Spec.VCPU = 16
	*report.Candidates[0].Spec.MemoryGiB = 64
	result, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	candidate := result.CandidateSet.Candidates[0]
	assertFloat(t, "cpuHeadroom", candidate.StaticFeatures.CPUHeadroom, 0.5)
	assertFloat(t, "memoryHeadroom", candidate.StaticFeatures.MemoryHeadroom, 0.5)
}

func TestAdaptUsesPerDeviceMinimumForMultiGPU(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-candidates.json", "a-response-candidates.json")
	*profile.ApplicationProfile.Requirements.Accelerator.CountMin = 2
	*report.Candidates[0].Spec.AcceleratorCount = 2
	*report.Candidates[0].Spec.AcceleratorMemoryGB = 64
	result, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	assertFloat(t, "minimum per device", result.CandidateSet.Requirement.HardConstraints.MinGPUMemoryGB, 24)
	assertFloat(t, "resource total", result.CandidateSet.Candidates[0].Resource.GPUMemoryTotalGB, 64)
}

func TestAdaptOmitsMissingServiceObjectivesInsteadOfFabricatingZero(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-candidates.json", "a-response-candidates.json")
	profile.ApplicationProfile.Requirements.SLO.LatencyP95MsMax = nil
	profile.ApplicationProfile.Requirements.SLO.ThroughputRPSMin = nil
	profile.ApplicationProfile.Requirements.Cost.CostPerHourMax = nil
	report.Validation.CostCapInCatalogCurrency = nil
	result, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	objective := result.CandidateSet.Requirement.ServiceObjective
	if objective.MaxLatencyMS != nil || objective.MinThroughputRPS != nil || objective.MaxHourlyCost != nil {
		t.Fatalf("missing objectives were fabricated: %+v", objective)
	}
	for _, warning := range []string{WarningMaxLatencyOmitted, WarningMinThroughputOmitted, WarningMaxHourlyCostOmitted} {
		if !contains(result.Warnings, warning) {
			t.Errorf("warnings %v do not contain %q", result.Warnings, warning)
		}
	}
}

func TestAdaptBlocksInvalidAValidation(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-validation-invalid.json", "a-response-validation-invalid.json")
	_, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if !errors.Is(err, ErrAValidationFailed) {
		t.Fatalf("Adapt() error = %v, want ErrAValidationFailed", err)
	}
}

func TestAdaptRejectsDuplicateCandidateIDs(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-candidates.json", "a-response-candidates.json")
	report.Candidates = append(report.Candidates, report.Candidates[0])
	_, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err == nil || !strings.Contains(err.Error(), "duplicates resourceId") {
		t.Fatalf("Adapt() error = %v", err)
	}
}

func TestAdaptRejectsInvalidCandidateWithoutPanic(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-candidates.json", "a-response-candidates.json")
	report.Candidates[0].Spec.SpecID = ""
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("Adapt() panicked: %v", recovered)
		}
	}()
	_, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err == nil || !strings.Contains(err.Error(), "spec.spec_id is required") {
		t.Fatalf("Adapt() error = %v", err)
	}
}

func TestAdaptIsDeterministic(t *testing.T) {
	profile, report := loadActualFixture(t, "a-profile-candidates.json", "a-response-candidates.json")
	first, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Adapt(profile, report, demoObservedAt, DefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("same adapter input produced different output")
	}
}

func TestPolicyBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Policy)
	}{
		{"negative overProvisioning", func(p *Policy) { p.DefaultOverProvisioning = -0.01 }},
		{"overProvisioning above one", func(p *Policy) { p.DefaultOverProvisioning = 1.01 }},
		{"NaN overProvisioning", func(p *Policy) { p.DefaultOverProvisioning = math.NaN() }},
		{"negative compatibility", func(p *Policy) { p.GPUCompatibility = -0.01 }},
		{"window zero", func(p *Policy) { p.MonitoringWindowSeconds = 0 }},
		{"window too large", func(p *Policy) { p.MonitoringWindowSeconds = domain.MaxMonitoringWindowSeconds + 1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy := DefaultPolicy()
			test.mutate(&policy)
			if err := policy.Validate(); err == nil {
				t.Fatal("Policy.Validate() accepted invalid boundary")
			}
		})
	}

	for _, value := range []float64{0, 1} {
		policy := DefaultPolicy()
		policy.DefaultOverProvisioning = value
		if err := policy.Validate(); err != nil {
			t.Errorf("Policy.Validate() rejected boundary %v: %v", value, err)
		}
	}
}

func loadActualFixture(t *testing.T, profileName, responseName string) (acontract.ProfileDocument, acontract.SelectionReport) {
	t.Helper()
	profile, err := acontract.DecodeProfileFile("../../fixtures/demo/" + profileName)
	if err != nil {
		t.Fatal(err)
	}
	report, err := acontract.DecodeSelectionReportFile("../../fixtures/demo/" + responseName)
	if err != nil {
		t.Fatal(err)
	}
	return profile, report
}

func assertFloat(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
