// Package demoadapter converts the pinned AI-MCMP A contract into B domain
// inputs according to Demo Integration Contract v0.1.
package demoadapter

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"ai-mcmp-b-agent/internal/acontract"
	"ai-mcmp-b-agent/internal/domain"
)

const mibPerGiB = 1024.0

var ErrAValidationFailed = errors.New("A validation failed")

type Result struct {
	CandidateSet domain.FeasibleCandidateSet
	Monitoring   domain.MonitoringSnapshot
	Warnings     []string
}

func Adapt(
	profile acontract.ProfileDocument,
	report acontract.SelectionReport,
	observedAt time.Time,
	policy Policy,
) (Result, error) {
	if err := policy.Validate(); err != nil {
		return Result{}, fmt.Errorf("validate demo adapter policy: %w", err)
	}
	if observedAt.IsZero() {
		return Result{}, fmt.Errorf("demo observedAt is required")
	}
	if report.Validation.Valid == nil {
		return Result{}, fmt.Errorf("A response validation.valid is required")
	}
	if !*report.Validation.Valid {
		detail := strings.Join(report.Validation.Errors, "; ")
		if detail == "" {
			detail = "no validation detail provided"
		}
		return Result{}, fmt.Errorf("%w: %s", ErrAValidationFailed, detail)
	}
	if profile.ApplicationProfile.ProfileID == "" {
		return Result{}, fmt.Errorf("A profile application_profile.profile_id is required")
	}
	if report.ProfileID == "" {
		return Result{}, fmt.Errorf("A response profile_id is required")
	}
	if profile.ApplicationProfile.ProfileID != report.ProfileID {
		return Result{}, fmt.Errorf("A profile_id mismatch: request %q, response %q", profile.ApplicationProfile.ProfileID, report.ProfileID)
	}
	if profile.ApplicationProfile.Workload.TaskType != "LLM_INFERENCE" {
		return Result{}, fmt.Errorf("unsupported A workload %q; want LLM_INFERENCE", profile.ApplicationProfile.Workload.TaskType)
	}
	if report.Candidates == nil {
		return Result{}, fmt.Errorf("A response candidates is required and must be an array")
	}

	hard, err := mapHardConstraints(profile.ApplicationProfile.Requirements, report.Validation)
	if err != nil {
		return Result{}, err
	}
	serviceObjective, objectiveWarnings, err := mapServiceObjective(profile.ApplicationProfile.Requirements, report.Validation)
	if err != nil {
		return Result{}, err
	}

	warnings := []string{WarningObjectiveDefaulted}
	if len(report.Candidates) > 0 {
		warnings = append(warnings,
			WarningOverProvisioningDefaulted,
			WarningADatasheetIgnored,
			WarningStaticFallback,
		)
	}
	warnings = append(warnings, objectiveWarnings...)

	candidates := make([]domain.Candidate, 0, len(report.Candidates))
	seen := make(map[string]struct{}, len(report.Candidates))
	for index, candidate := range report.Candidates {
		mapped, candidateWarnings, err := mapCandidate(candidate, hard, policy)
		if err != nil {
			return Result{}, fmt.Errorf("A candidates[%d]: %w", index, err)
		}
		if _, exists := seen[mapped.ResourceID]; exists {
			return Result{}, fmt.Errorf("A candidates[%d].spec.spec_id duplicates resourceId %q", index, mapped.ResourceID)
		}
		seen[mapped.ResourceID] = struct{}{}
		candidates = append(candidates, mapped)
		for _, warning := range candidateWarnings {
			warnings = appendUnique(warnings, warning)
		}
	}

	excluded := make([]domain.ExcludedResource, 0, len(report.Excluded))
	for index, item := range report.Excluded {
		if item.SpecID == "" {
			return Result{}, fmt.Errorf("A excluded[%d].spec_id is required", index)
		}
		excluded = append(excluded, domain.ExcludedResource{ResourceID: item.SpecID, Reasons: cloneStrings(item.Reasons)})
	}

	windowSeconds := policy.MonitoringWindowSeconds
	return Result{
		CandidateSet: domain.FeasibleCandidateSet{
			SchemaVersion: domain.SchemaVersion1,
			RequestID:     report.ProfileID,
			ObservedAt:    observedAt,
			Requirement: domain.Requirement{
				WorkloadType:     domain.WorkloadInference,
				Objective:        policy.DefaultObjective,
				HardConstraints:  hard,
				ServiceObjective: serviceObjective,
			},
			Candidates:        candidates,
			ExcludedResources: excluded,
		},
		Monitoring: domain.MonitoringSnapshot{
			SchemaVersion: domain.SchemaVersion1,
			ObservedAt:    observedAt,
			WindowSeconds: &windowSeconds,
			Profiles:      []domain.MonitoringProfile{},
		},
		Warnings: warnings,
	}, nil
}

func mapHardConstraints(requirements acontract.Requirements, validation acontract.ValidationResult) (domain.HardConstraints, error) {
	compute := requirements.Compute
	if compute.CPUCoresMin == nil || *compute.CPUCoresMin < 1 {
		return domain.HardConstraints{}, fmt.Errorf("A profile compute.cpu_cores_min must be at least 1")
	}
	if compute.MemoryMiBMin == nil || *compute.MemoryMiBMin < 1 {
		return domain.HardConstraints{}, fmt.Errorf("A profile compute.memory_mib_min must be at least 1")
	}
	accelerator := requirements.Accelerator
	if accelerator.Required == nil {
		return domain.HardConstraints{}, fmt.Errorf("A profile accelerator.required is required")
	}

	gpuCount := 0
	minGPUMemoryGB := 0.0
	if *accelerator.Required {
		if accelerator.CountMin == nil || *accelerator.CountMin < 1 {
			return domain.HardConstraints{}, fmt.Errorf("A profile accelerator.count_min must be at least 1 when required")
		}
		if accelerator.MemoryMiBMinPerDevice == nil || *accelerator.MemoryMiBMinPerDevice < 0 {
			return domain.HardConstraints{}, fmt.Errorf("A profile accelerator.memory_mib_min_per_device must be non-negative")
		}
		gpuCount = *accelerator.CountMin
		minGPUMemoryGB = float64(*accelerator.MemoryMiBMinPerDevice) / mibPerGiB
		if validation.Footprint != nil {
			gpuCount = max(gpuCount, validation.Footprint.RequiredGPUCount)
			minGPUMemoryGB = math.Max(minGPUMemoryGB, validation.Footprint.PerDeviceGPUMemGiB)
		}
	}

	minCPU := *compute.CPUCoresMin
	minMemoryGB := float64(*compute.MemoryMiBMin) / mibPerGiB
	return domain.HardConstraints{
		MinCPUCores:    &minCPU,
		MinMemoryGB:    &minMemoryGB,
		GPUCount:       &gpuCount,
		MinGPUMemoryGB: &minGPUMemoryGB,
	}, nil
}

func mapServiceObjective(requirements acontract.Requirements, validation acontract.ValidationResult) (domain.ServiceObjective, []string, error) {
	warnings := make([]string, 0, 3)
	latency := cloneFloat(requirements.SLO.LatencyP95MsMax)
	if latency == nil {
		warnings = append(warnings, WarningMaxLatencyOmitted)
	} else if !positiveFinite(*latency) {
		return domain.ServiceObjective{}, nil, fmt.Errorf("A profile slo.latency_p95_ms_max must be finite and positive when present")
	}
	throughput := cloneFloat(requirements.SLO.ThroughputRPSMin)
	if throughput == nil {
		warnings = append(warnings, WarningMinThroughputOmitted)
	} else if !positiveFinite(*throughput) {
		return domain.ServiceObjective{}, nil, fmt.Errorf("A profile slo.throughput_rps_min must be finite and positive when present")
	}

	var cost *float64
	if requirements.Cost.CostPerHourMax == nil {
		warnings = append(warnings, WarningMaxHourlyCostOmitted)
	} else {
		if validation.CostCapInCatalogCurrency == nil {
			return domain.ServiceObjective{}, nil, fmt.Errorf("A response validation.cost_cap_in_catalog_currency is required when the profile has a cost cap")
		}
		if !positiveFinite(*validation.CostCapInCatalogCurrency) {
			return domain.ServiceObjective{}, nil, fmt.Errorf("A response converted cost cap must be finite and positive")
		}
		cost = cloneFloat(validation.CostCapInCatalogCurrency)
	}
	return domain.ServiceObjective{
		MaxLatencyMS:     latency,
		MinThroughputRPS: throughput,
		MaxHourlyCost:    cost,
	}, warnings, nil
}

func mapCandidate(candidate acontract.Candidate, hard domain.HardConstraints, policy Policy) (domain.Candidate, []string, error) {
	spec := candidate.Spec
	if spec.SpecID == "" {
		return domain.Candidate{}, nil, fmt.Errorf("spec.spec_id is required")
	}
	if spec.VCPU == nil || *spec.VCPU < 1 {
		return domain.Candidate{}, nil, fmt.Errorf("spec.vcpu must be at least 1")
	}
	if spec.MemoryGiB == nil || !positiveFinite(*spec.MemoryGiB) {
		return domain.Candidate{}, nil, fmt.Errorf("spec.memory_gib must be finite and positive")
	}
	if spec.AcceleratorCount == nil || *spec.AcceleratorCount < 0 {
		return domain.Candidate{}, nil, fmt.Errorf("spec.accelerator_count must be non-negative")
	}
	if spec.AcceleratorMemoryGB == nil || !finiteAtLeast(*spec.AcceleratorMemoryGB, 0) {
		return domain.Candidate{}, nil, fmt.Errorf("spec.accelerator_memory_gb must be finite and non-negative")
	}
	if spec.CostPerHour == nil || !finiteAtLeast(*spec.CostPerHour, 0) {
		return domain.Candidate{}, nil, fmt.Errorf("spec.cost_per_hour must be finite and non-negative")
	}
	if *spec.VCPU < *hard.MinCPUCores || *spec.MemoryGiB < *hard.MinMemoryGB {
		return domain.Candidate{}, nil, fmt.Errorf("candidate contradicts A hard-constraint result")
	}
	if *spec.AcceleratorCount < *hard.GPUCount {
		return domain.Candidate{}, nil, fmt.Errorf("candidate GPU count contradicts A hard-constraint result")
	}
	if *hard.GPUCount > 0 {
		if *spec.AcceleratorCount == 0 || *spec.AcceleratorMemoryGB/float64(*spec.AcceleratorCount) < *hard.MinGPUMemoryGB {
			return domain.Candidate{}, nil, fmt.Errorf("candidate per-device GPU memory contradicts A hard-constraint result")
		}
	}

	cpuHeadroom := normalizedHeadroom(float64(*spec.VCPU), float64(*hard.MinCPUCores))
	memoryHeadroom := normalizedHeadroom(*spec.MemoryGiB, *hard.MinMemoryGB)
	gpuCompatibility := clamp01(policy.GPUCompatibility)
	overProvisioning := clamp01(policy.DefaultOverProvisioning)
	gpuModel := spec.AcceleratorModel
	warnings := []string{}
	if gpuModel == "" {
		if *spec.AcceleratorCount > 0 {
			return domain.Candidate{}, nil, fmt.Errorf("spec.accelerator_model is required for a GPU candidate")
		}
		gpuModel = policy.NoAcceleratorModel
		warnings = append(warnings, WarningNoGPUModelDefaulted)
	}

	cpu := *spec.VCPU
	memory := *spec.MemoryGiB
	gpuCount := *spec.AcceleratorCount
	gpuMemory := *spec.AcceleratorMemoryGB
	hourlyCost := *spec.CostPerHour
	return domain.Candidate{
		ResourceID: spec.SpecID,
		Resource: domain.Resource{
			CPUCores:         &cpu,
			MemoryTotalGB:    &memory,
			GPUModel:         gpuModel,
			GPUCount:         &gpuCount,
			GPUMemoryTotalGB: &gpuMemory,
			HourlyCost:       &hourlyCost,
		},
		StaticFeatures: domain.StaticFeatures{
			CPUHeadroom:      &cpuHeadroom,
			MemoryHeadroom:   &memoryHeadroom,
			GPUCompatibility: &gpuCompatibility,
			OverProvisioning: &overProvisioning,
		},
	}, warnings, nil
}

func normalizedHeadroom(total, required float64) float64 {
	if total <= 0 || math.IsNaN(total) || math.IsInf(total, 0) || math.IsNaN(required) || math.IsInf(required, 0) {
		return 0
	}
	return clamp01((total - required) / total)
}

func clamp01(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}

func positiveFinite(value float64) bool {
	return finiteAtLeast(value, math.SmallestNonzeroFloat64)
}

func finiteAtLeast(value, minimum float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= minimum
}

func cloneFloat(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneStrings(values []string) []string {
	if values == nil {
		return nil
	}
	return append([]string(nil), values...)
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}
