package validation

import (
	"fmt"
	"math"
	"time"

	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
)

func CandidateSet(input domain.FeasibleCandidateSet) error {
	if input.SchemaVersion != domain.SchemaVersion1 {
		return domain.NewValidationError("schemaVersion", "unsupported version %q; want %q", input.SchemaVersion, domain.SchemaVersion1)
	}
	if input.RequestID == "" {
		return domain.NewValidationError("requestId", "must not be empty")
	}
	if input.ObservedAt.IsZero() {
		return domain.NewValidationError("observedAt", "is required")
	}
	if input.Requirement.WorkloadType != domain.WorkloadInference {
		return domain.NewValidationError("requirement.workloadType", "unsupported workload %q", input.Requirement.WorkloadType)
	}
	if _, err := policy.Weights(input.Requirement.Objective); err != nil {
		return domain.NewValidationError("requirement.objective", "%v", err)
	}
	if err := hardConstraints(input.Requirement.HardConstraints); err != nil {
		return err
	}
	if err := serviceObjective(input.Requirement.ServiceObjective); err != nil {
		return err
	}
	if input.Candidates == nil {
		return domain.NewValidationError("candidates", "is required and must be an array")
	}

	seen := make(map[string]struct{}, len(input.Candidates))
	for index, candidate := range input.Candidates {
		path := fmt.Sprintf("candidates[%d]", index)
		if candidate.ResourceID == "" {
			return domain.NewValidationError(path+".resourceId", "must not be empty")
		}
		if _, exists := seen[candidate.ResourceID]; exists {
			return domain.NewValidationError(path+".resourceId", "duplicate resourceId %q", candidate.ResourceID)
		}
		seen[candidate.ResourceID] = struct{}{}
		if err := resource(path+".resource", candidate.Resource); err != nil {
			return err
		}
		if err := staticFeatures(path+".staticFeatures", candidate.StaticFeatures); err != nil {
			return err
		}
	}
	return nil
}

func hardConstraints(value domain.HardConstraints) error {
	if err := requiredInt("requirement.hardConstraints.minCpuCores", value.MinCPUCores, 1); err != nil {
		return err
	}
	if err := requiredFloatExclusive("requirement.hardConstraints.minMemoryGb", value.MinMemoryGB, 0); err != nil {
		return err
	}
	if err := requiredInt("requirement.hardConstraints.gpuCount", value.GPUCount, 0); err != nil {
		return err
	}
	return requiredFloat("requirement.hardConstraints.minGpuMemoryGb", value.MinGPUMemoryGB, 0, math.Inf(1))
}

func serviceObjective(value domain.ServiceObjective) error {
	if err := requiredFloatExclusive("requirement.serviceObjective.maxLatencyMs", value.MaxLatencyMS, 0); err != nil {
		return err
	}
	if err := requiredFloatExclusive("requirement.serviceObjective.minThroughputRps", value.MinThroughputRPS, 0); err != nil {
		return err
	}
	return requiredFloatExclusive("requirement.serviceObjective.maxHourlyCost", value.MaxHourlyCost, 0)
}

func resource(path string, value domain.Resource) error {
	if err := requiredInt(path+".cpuCores", value.CPUCores, 1); err != nil {
		return err
	}
	if err := requiredFloatExclusive(path+".memoryTotalGb", value.MemoryTotalGB, 0); err != nil {
		return err
	}
	if value.GPUModel == "" {
		return domain.NewValidationError(path+".gpuModel", "must not be empty")
	}
	if err := requiredInt(path+".gpuCount", value.GPUCount, 0); err != nil {
		return err
	}
	if err := requiredFloat(path+".gpuMemoryTotalGb", value.GPUMemoryTotalGB, 0, math.Inf(1)); err != nil {
		return err
	}
	return requiredFloat(path+".hourlyCost", value.HourlyCost, 0, math.Inf(1))
}

func staticFeatures(path string, value domain.StaticFeatures) error {
	if err := requiredFloat(path+".cpuHeadroom", value.CPUHeadroom, 0, math.Inf(1)); err != nil {
		return err
	}
	if err := requiredFloat(path+".memoryHeadroom", value.MemoryHeadroom, 0, math.Inf(1)); err != nil {
		return err
	}
	if err := requiredFloat(path+".gpuCompatibility", value.GPUCompatibility, 0, 1); err != nil {
		return err
	}
	return requiredFloat(path+".overProvisioning", value.OverProvisioning, 0, 1)
}

func Monitoring(input domain.MonitoringSnapshot) error {
	if input.SchemaVersion != domain.SchemaVersion1 {
		return domain.NewValidationError("schemaVersion", "unsupported version %q; want %q", input.SchemaVersion, domain.SchemaVersion1)
	}
	if input.ObservedAt.IsZero() {
		return domain.NewValidationError("observedAt", "is required")
	}
	if input.WindowSeconds == nil {
		return domain.NewValidationError("windowSeconds", "is required")
	}
	if *input.WindowSeconds < 1 {
		return domain.NewValidationError("windowSeconds", "must be at least 1")
	}
	if *input.WindowSeconds > domain.MaxMonitoringWindowSeconds {
		return domain.NewValidationError("windowSeconds", "must be at most %d", domain.MaxMonitoringWindowSeconds)
	}
	if input.Profiles == nil {
		return domain.NewValidationError("profiles", "is required and must be an array")
	}

	seenCurrent := make(map[string]struct{}, len(input.Profiles))
	seenObservation := make(map[string]struct{}, len(input.Profiles)+len(input.History))
	for index, profile := range input.Profiles {
		path := fmt.Sprintf("profiles[%d]", index)
		if err := monitoringProfile(path, profile); err != nil {
			return err
		}
		if _, exists := seenCurrent[profile.ResourceID]; exists {
			return domain.NewValidationError(path+".resourceId", "duplicate current profile for %q", profile.ResourceID)
		}
		seenCurrent[profile.ResourceID] = struct{}{}
		key := observationKey(profile.ResourceID, input.ObservedAt)
		seenObservation[key] = struct{}{}
	}

	for index, observation := range input.History {
		path := fmt.Sprintf("history[%d]", index)
		if observation.ObservedAt.IsZero() {
			return domain.NewValidationError(path+".observedAt", "is required")
		}
		if observation.ObservedAt.After(input.ObservedAt) {
			return domain.NewValidationError(path+".observedAt", "future observation %s exceeds snapshot time %s", observation.ObservedAt.Format(time.RFC3339), input.ObservedAt.Format(time.RFC3339))
		}
		if err := monitoringProfile(path, observation.MonitoringProfile); err != nil {
			return err
		}
		key := observationKey(observation.ResourceID, observation.ObservedAt)
		if _, exists := seenObservation[key]; exists {
			return domain.NewValidationError(path+".observedAt", "duplicate observation for resourceId %q at %s", observation.ResourceID, observation.ObservedAt.Format(time.RFC3339))
		}
		seenObservation[key] = struct{}{}
	}
	return nil
}

func monitoringProfile(path string, value domain.MonitoringProfile) error {
	if value.ResourceID == "" {
		return domain.NewValidationError(path+".resourceId", "must not be empty")
	}
	if value.SampleCount == nil {
		return domain.NewValidationError(path+".sampleCount", "is required")
	}
	if *value.SampleCount < 0 {
		return domain.NewValidationError(path+".sampleCount", "must be at least 0")
	}
	if *value.SampleCount > domain.MaxMonitoringSampleCount {
		return domain.NewValidationError(path+".sampleCount", "must be at most %d", domain.MaxMonitoringSampleCount)
	}
	if value.Stale == nil {
		return domain.NewValidationError(path+".stale", "is required")
	}
	checks := []struct {
		name  string
		value *float64
		min   float64
		max   float64
	}{
		{"cpuUtilization", value.CPUUtilization, 0, 1},
		{"memoryUtilization", value.MemoryUtilization, 0, 1},
		{"gpuUtilization", value.GPUUtilization, 0, 1},
		{"gpuMemoryUtilization", value.GPUMemoryUtilization, 0, 1},
		{"latencyP95Ms", value.LatencyP95MS, 0, math.Inf(1)},
		{"throughputRps", value.ThroughputRPS, 0, math.Inf(1)},
		{"failureRate", value.FailureRate, 0, 1},
		{"deploymentSuccessRate", value.DeploymentSuccessRate, 0, 1},
	}
	for _, check := range checks {
		if check.value != nil {
			if err := finiteRange(path+"."+check.name, *check.value, check.min, check.max); err != nil {
				return err
			}
		}
	}
	if value.QueueLength != nil && *value.QueueLength < 0 {
		return domain.NewValidationError(path+".queueLength", "must be at least 0")
	}
	return nil
}

func CurrentDeployment(value *domain.CurrentDeployment, referenceTime time.Time) error {
	if value == nil {
		return nil
	}
	if value.SchemaVersion != domain.SchemaVersion1 {
		return domain.NewValidationError("current.schemaVersion", "unsupported version %q; want %q", value.SchemaVersion, domain.SchemaVersion1)
	}
	if value.DeployedResourceID == "" {
		return domain.NewValidationError("current.deployedResourceId", "must not be empty")
	}
	if value.ReplicaCount == nil {
		return domain.NewValidationError("current.replicaCount", "is required")
	}
	if *value.ReplicaCount < 1 {
		return domain.NewValidationError("current.replicaCount", "must be at least 1")
	}
	if value.LastScaledAt != nil && value.LastScaledAt.After(referenceTime) {
		return domain.NewValidationError("current.lastScaledAt", "future timestamp %s exceeds snapshot time %s", value.LastScaledAt.Format(time.RFC3339), referenceTime.Format(time.RFC3339))
	}
	return nil
}

func observationKey(resourceID string, observedAt time.Time) string {
	return resourceID + "\x00" + observedAt.UTC().Format(time.RFC3339Nano)
}

func requiredInt(path string, value *int, minimum int) error {
	if value == nil {
		return domain.NewValidationError(path, "is required")
	}
	if *value < minimum {
		return domain.NewValidationError(path, "must be at least %d", minimum)
	}
	return nil
}

func requiredFloat(path string, value *float64, minimum, maximum float64) error {
	if value == nil {
		return domain.NewValidationError(path, "is required")
	}
	return finiteRange(path, *value, minimum, maximum)
}

func requiredFloatExclusive(path string, value *float64, minimum float64) error {
	if value == nil {
		return domain.NewValidationError(path, "is required")
	}
	if math.IsNaN(*value) || math.IsInf(*value, 0) || *value <= minimum {
		return domain.NewValidationError(path, "must be finite and greater than %g", minimum)
	}
	return nil
}

func finiteRange(path string, value, minimum, maximum float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < minimum || value > maximum {
		return domain.NewValidationError(path, "must be finite and between %g and %g", minimum, maximum)
	}
	return nil
}
