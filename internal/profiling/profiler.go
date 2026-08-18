package profiling

import (
	"math"
	"sort"
	"time"

	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
)

const scoringMetricCount = 8

func BuildAll(snapshot domain.MonitoringSnapshot, objective domain.ServiceObjective, config policy.Config) map[string]domain.DynamicProfile {
	timelines := Timelines(snapshot)
	result := make(map[string]domain.DynamicProfile, len(timelines))
	for resourceID, timeline := range timelines {
		result[resourceID] = build(resourceID, timeline, snapshot, objective, config)
	}
	return result
}

func build(
	resourceID string,
	timeline []TimedProfile,
	snapshot domain.MonitoringSnapshot,
	objective domain.ServiceObjective,
	config policy.Config,
) domain.DynamicProfile {
	profile := domain.DynamicProfile{ResourceID: resourceID}
	var usable []TimedProfile
	for _, observation := range timeline {
		if observation.Profile.Stale != nil && *observation.Profile.Stale {
			profile.ExcludedStaleCount++
			continue
		}
		if !hasAnyMetric(observation.Profile) {
			profile.ExcludedUnusableCount++
			continue
		}
		usable = append(usable, observation)
	}
	profile.ValidObservationCount = len(usable)
	if len(usable) == 0 {
		return profile
	}

	latest := usable[len(usable)-1].ObservedAt
	profile.LatestObservedAt = &latest
	profile.CPUUtilization = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.CPUUtilization }))
	profile.MemoryUtilization = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.MemoryUtilization }))
	profile.GPUUtilization = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.GPUUtilization }))
	profile.GPUMemoryUtilization = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.GPUMemoryUtilization }))
	profile.LatencyP95MS = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.LatencyP95MS }))
	profile.ThroughputRPS = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.ThroughputRPS }))
	profile.QueueLength = floatStats(collectInt(usable, func(p domain.MonitoringProfile) *int { return p.QueueLength }))
	profile.FailureRate = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.FailureRate }))
	profile.DeploymentSuccessRate = floatStats(collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.DeploymentSuccessRate }))
	profile.QueueTrendPerWindow = queueTrend(usable, time.Duration(*snapshot.WindowSeconds)*time.Second)
	profile.SaturationRatio = saturationRatio(usable, *objective.MaxLatencyMS, config.HighQueue)

	presentScoringMetrics := 0
	for _, observation := range usable {
		presentScoringMetrics += scoringFieldsPresent(observation.Profile)
		profile.TotalSampleCount += *observation.Profile.SampleCount
	}
	profile.DataCompleteness = float64(presentScoringMetrics) / float64(len(usable)*scoringMetricCount)
	maxFreshAge := time.Duration(float64(*snapshot.WindowSeconds)*config.FreshnessWindowCount) * time.Second
	age := snapshot.ObservedAt.Sub(latest)
	if age <= 0 {
		profile.Freshness = 1
	} else {
		profile.Freshness = clamp(1 - float64(age)/float64(maxFreshAge))
	}
	profile.SampleAdequacy = clamp(float64(profile.TotalSampleCount) / float64(config.MinSampleCount))
	if presentScoringMetrics > 0 {
		profile.Confidence = clamp(
			0.40*profile.DataCompleteness +
				0.30*profile.Freshness +
				0.30*profile.SampleAdequacy,
		)
	}
	return profile
}

func collectFloat(observations []TimedProfile, getter func(domain.MonitoringProfile) *float64) []float64 {
	values := make([]float64, 0, len(observations))
	for _, observation := range observations {
		if value := getter(observation.Profile); value != nil {
			values = append(values, *value)
		}
	}
	return values
}

func collectInt(observations []TimedProfile, getter func(domain.MonitoringProfile) *int) []float64 {
	values := make([]float64, 0, len(observations))
	for _, observation := range observations {
		if value := getter(observation.Profile); value != nil {
			values = append(values, float64(*value))
		}
	}
	return values
}

func floatStats(values []float64) domain.MetricStats {
	if len(values) == 0 {
		return domain.MetricStats{}
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	mean := 0.0
	for _, value := range values {
		mean += value
	}
	mean /= float64(len(values))
	maximum := sorted[len(sorted)-1]
	// Nearest-rank P95 is simple to reproduce by hand and does not invent an
	// interpolated value that was never observed.
	p95Index := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	p95 := sorted[p95Index]
	return domain.MetricStats{Mean: &mean, Max: &maximum, P95: &p95}
}

func queueTrend(observations []TimedProfile, window time.Duration) *float64 {
	var points []TimedProfile
	for _, observation := range observations {
		if observation.Profile.QueueLength != nil {
			points = append(points, observation)
		}
	}
	if len(points) < 2 {
		return nil
	}
	base := points[0].ObservedAt
	meanX, meanY := 0.0, 0.0
	for _, point := range points {
		meanX += float64(point.ObservedAt.Sub(base)) / float64(window)
		meanY += float64(*point.Profile.QueueLength)
	}
	meanX /= float64(len(points))
	meanY /= float64(len(points))
	numerator, denominator := 0.0, 0.0
	for _, point := range points {
		x := float64(point.ObservedAt.Sub(base))/float64(window) - meanX
		y := float64(*point.Profile.QueueLength) - meanY
		numerator += x * y
		denominator += x * x
	}
	if denominator == 0 {
		return nil
	}
	trend := numerator / denominator
	return &trend
}

func saturationRatio(observations []TimedProfile, maxLatencyMS float64, highQueue int) *float64 {
	evaluable, saturated := 0, 0
	for _, observation := range observations {
		profile := observation.Profile
		if profile.GPUUtilization == nil && profile.GPUMemoryUtilization == nil && profile.LatencyP95MS == nil && profile.QueueLength == nil {
			continue
		}
		evaluable++
		if (profile.GPUUtilization != nil && *profile.GPUUtilization >= 0.85) ||
			(profile.GPUMemoryUtilization != nil && *profile.GPUMemoryUtilization >= 0.90) ||
			(profile.LatencyP95MS != nil && *profile.LatencyP95MS > maxLatencyMS) ||
			(profile.QueueLength != nil && *profile.QueueLength > highQueue) {
			saturated++
		}
	}
	if evaluable == 0 {
		return nil
	}
	ratio := float64(saturated) / float64(evaluable)
	return &ratio
}

func scoringFieldsPresent(profile domain.MonitoringProfile) int {
	count := 0
	fields := []*float64{
		profile.CPUUtilization, profile.MemoryUtilization,
		profile.GPUUtilization, profile.GPUMemoryUtilization,
		profile.LatencyP95MS, profile.ThroughputRPS,
		profile.FailureRate, profile.DeploymentSuccessRate,
	}
	for _, field := range fields {
		if field != nil {
			count++
		}
	}
	return count
}

func RoundedForOutput(input domain.DynamicProfile) domain.DynamicProfile {
	result := input
	result.CPUUtilization = roundedStats(result.CPUUtilization)
	result.MemoryUtilization = roundedStats(result.MemoryUtilization)
	result.GPUUtilization = roundedStats(result.GPUUtilization)
	result.GPUMemoryUtilization = roundedStats(result.GPUMemoryUtilization)
	result.LatencyP95MS = roundedStats(result.LatencyP95MS)
	result.ThroughputRPS = roundedStats(result.ThroughputRPS)
	result.QueueLength = roundedStats(result.QueueLength)
	result.FailureRate = roundedStats(result.FailureRate)
	result.DeploymentSuccessRate = roundedStats(result.DeploymentSuccessRate)
	result.QueueTrendPerWindow = roundedPointer(result.QueueTrendPerWindow)
	result.SaturationRatio = roundedPointer(result.SaturationRatio)
	result.DataCompleteness = round6(result.DataCompleteness)
	result.Freshness = round6(result.Freshness)
	result.SampleAdequacy = round6(result.SampleAdequacy)
	result.Confidence = round6(result.Confidence)
	return result
}

func roundedStats(input domain.MetricStats) domain.MetricStats {
	return domain.MetricStats{
		Mean: roundedPointer(input.Mean),
		Max:  roundedPointer(input.Max),
		P95:  roundedPointer(input.P95),
	}
}

func roundedPointer(value *float64) *float64 {
	if value == nil {
		return nil
	}
	rounded := round6(*value)
	return &rounded
}

func round6(value float64) float64 {
	return math.Round(value*1_000_000) / 1_000_000
}

func clamp(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}
