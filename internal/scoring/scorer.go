package scoring

import (
	"fmt"
	"math"

	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
	"ai-mcmp-b-agent/internal/profiling"
)

func ScoreCandidate(
	candidate domain.Candidate,
	dynamicProfile *domain.DynamicProfile,
	objective domain.ServiceObjective,
	policyName string,
) (domain.RankingItem, error) {
	if err := validateScoringInputs(candidate, dynamicProfile, objective); err != nil {
		return domain.RankingItem{}, fmt.Errorf("score candidate %s: %w", candidate.ResourceID, err)
	}
	weights, err := policy.Weights(policyName)
	if err != nil {
		return domain.RankingItem{}, err
	}

	staticScore := staticSuitability(candidate.StaticFeatures)
	costScore, err := costEfficiency(*candidate.Resource.HourlyCost, *objective.MaxHourlyCost)
	if err != nil {
		return domain.RankingItem{}, err
	}
	var availabilityScore, performanceScore, reliabilityScore *float64
	warnings := make([]string, 0, 3)
	reasons := make([]string, 0, 4)
	fallbackUsed := dynamicProfile == nil || dynamicProfile.ValidObservationCount == 0 || dynamicProfile.DataCompleteness < 1
	confidence := 0.0

	if dynamicProfile != nil && dynamicProfile.ValidObservationCount > 0 {
		availabilityScore = availability(*dynamicProfile)
		performanceScore = performance(*dynamicProfile, objective)
		reliabilityScore = reliability(*dynamicProfile)
		confidence = dynamicProfile.Confidence
		if dynamicProfile.LatencyP95MS.P95 != nil {
			if *dynamicProfile.LatencyP95MS.P95 <= *objective.MaxLatencyMS {
				reasons = append(reasons, "P95_LATENCY_WITHIN_SLA")
			} else {
				warnings = append(warnings, "LATENCY_SLA_VIOLATION")
			}
		}
		if dynamicProfile.DeploymentSuccessRate.Mean != nil && *dynamicProfile.DeploymentSuccessRate.Mean >= 0.95 {
			reasons = append(reasons, "HIGH_DEPLOYMENT_SUCCESS_RATE")
		}
	}
	if fallbackUsed {
		// Missing-data warnings are explicit metadata. They deliberately do not
		// alter finalScore; any future demotion must be a visible policy choice.
		warnings = append(warnings, "MISSING_DYNAMIC_PROFILE", "STATIC_FALLBACK_USED")
	}

	subScores := domain.SubScores{
		StaticSuitability: &staticScore,
		Availability:      availabilityScore,
		Performance:       performanceScore,
		CostEfficiency:    &costScore,
		Reliability:       reliabilityScore,
	}
	finalScore, err := finalScore(subScores, weights)
	if err != nil {
		return domain.RankingItem{}, fmt.Errorf("score candidate %s: %w", candidate.ResourceID, err)
	}
	if *candidate.Resource.HourlyCost <= *objective.MaxHourlyCost {
		reasons = append(reasons, "COST_WITHIN_OBJECTIVE")
	}
	reasons = append(reasons, "HARD_CONSTRAINTS_PREVALIDATED_BY_A")

	item := domain.RankingItem{
		ResourceID:    candidate.ResourceID,
		FinalScore:    round6(finalScore),
		RawFinalScore: finalScore,
		SubScores:     roundedSubScores(subScores),
		Reasons:       reasons,
		Warnings:      warnings,
		Confidence:    round6(confidence),
		FallbackUsed:  fallbackUsed,
	}
	if dynamicProfile != nil {
		rounded := profiling.RoundedForOutput(*dynamicProfile)
		item.DynamicProfile = &rounded
	}
	return item, nil
}

func staticSuitability(features domain.StaticFeatures) float64 {
	compatibility := clamp(*features.GPUCompatibility)
	headroom := (clamp(*features.CPUHeadroom) + clamp(*features.MemoryHeadroom)) / 2
	overProvisioning := clamp(*features.OverProvisioning)
	return clamp(0.5*compatibility + 0.4*headroom + 0.1*(1-overProvisioning))
}

func availability(profile domain.DynamicProfile) *float64 {
	return normalizedWeightedMean(
		weightedValue{oneMinus(profile.CPUUtilization.Mean), 0.15},
		weightedValue{oneMinus(profile.MemoryUtilization.Mean), 0.20},
		weightedValue{oneMinus(profile.GPUUtilization.Mean), 0.30},
		weightedValue{oneMinus(profile.GPUMemoryUtilization.Mean), 0.35},
	)
}

func performance(profile domain.DynamicProfile, objective domain.ServiceObjective) *float64 {
	var latencyScore, throughputScore *float64
	if profile.LatencyP95MS.P95 != nil {
		observed := *profile.LatencyP95MS.P95
		if observed < 1e-9 {
			observed = 1e-9
		}
		value := clamp(*objective.MaxLatencyMS / observed)
		latencyScore = &value
	}
	if profile.ThroughputRPS.Mean != nil {
		value := clamp(*profile.ThroughputRPS.Mean / *objective.MinThroughputRPS)
		throughputScore = &value
	}
	score := normalizedWeightedMean(
		weightedValue{latencyScore, 0.60},
		weightedValue{throughputScore, 0.40},
	)
	if score != nil && profile.LatencyP95MS.P95 != nil && *profile.LatencyP95MS.P95 > *objective.MaxLatencyMS {
		penalty := *objective.MaxLatencyMS / *profile.LatencyP95MS.P95
		if penalty < 0.4 {
			penalty = 0.4
		}
		value := clamp(*score * penalty)
		score = &value
	}
	return score
}

func costEfficiency(hourlyCost, maxHourlyCost float64) (float64, error) {
	if !finite(hourlyCost) || !finite(maxHourlyCost) {
		return 0, fmt.Errorf("cost inputs must be finite")
	}
	if hourlyCost < 0 {
		return 0, fmt.Errorf("hourly cost cannot be negative")
	}
	if maxHourlyCost <= 0 {
		return 1 / (1 + hourlyCost), nil
	}
	return clamp(1 - hourlyCost/maxHourlyCost), nil
}

func reliability(profile domain.DynamicProfile) *float64 {
	return normalizedWeightedMean(
		weightedValue{profile.DeploymentSuccessRate.Mean, 0.60},
		weightedValue{oneMinus(profile.FailureRate.Mean), 0.40},
	)
}

func finalScore(scores domain.SubScores, weights policy.ScoreWeights) (float64, error) {
	result := normalizedWeightedMean(
		weightedValue{scores.StaticSuitability, weights.StaticSuitability},
		weightedValue{scores.Availability, weights.Availability},
		weightedValue{scores.Performance, weights.Performance},
		weightedValue{scores.CostEfficiency, weights.CostEfficiency},
		weightedValue{scores.Reliability, weights.Reliability},
	)
	if result == nil {
		return 0, fmt.Errorf("no calculable sub-scores")
	}
	if !finite(*result) {
		return 0, fmt.Errorf("final score is not finite")
	}
	return clamp(*result), nil
}

func validateScoringInputs(candidate domain.Candidate, dynamicProfile *domain.DynamicProfile, objective domain.ServiceObjective) error {
	required := []struct {
		name  string
		value *float64
	}{
		{"resource.hourlyCost", candidate.Resource.HourlyCost},
		{"staticFeatures.cpuHeadroom", candidate.StaticFeatures.CPUHeadroom},
		{"staticFeatures.memoryHeadroom", candidate.StaticFeatures.MemoryHeadroom},
		{"staticFeatures.gpuCompatibility", candidate.StaticFeatures.GPUCompatibility},
		{"staticFeatures.overProvisioning", candidate.StaticFeatures.OverProvisioning},
		{"serviceObjective.maxLatencyMs", objective.MaxLatencyMS},
		{"serviceObjective.minThroughputRps", objective.MinThroughputRPS},
		{"serviceObjective.maxHourlyCost", objective.MaxHourlyCost},
	}
	for _, input := range required {
		if input.value == nil || !finite(*input.value) {
			return fmt.Errorf("%s must be present and finite", input.name)
		}
	}
	if *objective.MaxLatencyMS <= 0 || *objective.MinThroughputRPS <= 0 || *objective.MaxHourlyCost <= 0 {
		return fmt.Errorf("service objective values must be positive")
	}
	if dynamicProfile == nil {
		return nil
	}
	stats := []domain.MetricStats{
		dynamicProfile.CPUUtilization,
		dynamicProfile.MemoryUtilization,
		dynamicProfile.GPUUtilization,
		dynamicProfile.GPUMemoryUtilization,
		dynamicProfile.LatencyP95MS,
		dynamicProfile.ThroughputRPS,
		dynamicProfile.QueueLength,
		dynamicProfile.FailureRate,
		dynamicProfile.DeploymentSuccessRate,
	}
	for _, stat := range stats {
		for _, value := range []*float64{stat.Mean, stat.Max, stat.P95} {
			if value != nil && !finite(*value) {
				return fmt.Errorf("dynamic profile contains a non-finite metric")
			}
		}
	}
	metadata := []*float64{
		dynamicProfile.QueueTrendPerWindow,
		dynamicProfile.SaturationRatio,
		&dynamicProfile.DataCompleteness,
		&dynamicProfile.Freshness,
		&dynamicProfile.SampleAdequacy,
		&dynamicProfile.Confidence,
	}
	for _, value := range metadata {
		if value != nil && !finite(*value) {
			return fmt.Errorf("dynamic profile contains non-finite metadata")
		}
	}
	return nil
}

func finite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func roundedSubScores(input domain.SubScores) domain.SubScores {
	return domain.SubScores{
		StaticSuitability: roundedPointer(input.StaticSuitability),
		Availability:      roundedPointer(input.Availability),
		Performance:       roundedPointer(input.Performance),
		CostEfficiency:    roundedPointer(input.CostEfficiency),
		Reliability:       roundedPointer(input.Reliability),
	}
}

func roundedPointer(value *float64) *float64 {
	if value == nil {
		return nil
	}
	rounded := round6(*value)
	return &rounded
}
