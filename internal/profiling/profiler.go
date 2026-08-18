package profiling

import (
	"fmt"
	"math"
	"sort"
	"time"

	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
)

const scoringMetricCount = 8

func BuildAll(snapshot domain.MonitoringSnapshot, objective domain.ServiceObjective, config policy.Config) (map[string]domain.DynamicProfile, error) {
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid profiling config: %w", err)
	}
	window, err := validatedWindow(snapshot.WindowSeconds)
	if err != nil {
		return nil, err
	}
	if objective.MaxLatencyMS == nil || !isFinite(*objective.MaxLatencyMS) || *objective.MaxLatencyMS <= 0 {
		return nil, fmt.Errorf("max latency must be finite and positive")
	}
	timelines := Timelines(snapshot)
	result := make(map[string]domain.DynamicProfile, len(timelines))
	for resourceID, timeline := range timelines {
		profile, err := build(resourceID, timeline, snapshot, objective, config, window)
		if err != nil {
			return nil, fmt.Errorf("build profile %s: %w", resourceID, err)
		}
		result[resourceID] = profile
	}
	return result, nil
}

func build(
	resourceID string,
	timeline []TimedProfile,
	snapshot domain.MonitoringSnapshot,
	objective domain.ServiceObjective,
	config policy.Config,
	window time.Duration,
) (domain.DynamicProfile, error) {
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
		return profile, nil
	}

	latest := usable[len(usable)-1].ObservedAt
	profile.LatestObservedAt = &latest
	metricInputs := []struct {
		name   string
		target *domain.MetricStats
		values []float64
	}{
		{"cpuUtilization", &profile.CPUUtilization, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.CPUUtilization })},
		{"memoryUtilization", &profile.MemoryUtilization, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.MemoryUtilization })},
		{"gpuUtilization", &profile.GPUUtilization, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.GPUUtilization })},
		{"gpuMemoryUtilization", &profile.GPUMemoryUtilization, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.GPUMemoryUtilization })},
		{"latencyP95Ms", &profile.LatencyP95MS, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.LatencyP95MS })},
		{"throughputRps", &profile.ThroughputRPS, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.ThroughputRPS })},
		{"queueLength", &profile.QueueLength, collectInt(usable, func(p domain.MonitoringProfile) *int { return p.QueueLength })},
		{"failureRate", &profile.FailureRate, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.FailureRate })},
		{"deploymentSuccessRate", &profile.DeploymentSuccessRate, collectFloat(usable, func(p domain.MonitoringProfile) *float64 { return p.DeploymentSuccessRate })},
	}
	for _, input := range metricInputs {
		stats, err := floatStats(input.values)
		if err != nil {
			return domain.DynamicProfile{}, fmt.Errorf("%s statistics: %w", input.name, err)
		}
		*input.target = stats
	}
	trend, err := queueTrend(usable, window)
	if err != nil {
		return domain.DynamicProfile{}, fmt.Errorf("queue trend: %w", err)
	}
	profile.QueueTrendPerWindow = trend
	profile.SaturationRatio = saturationRatio(usable, *objective.MaxLatencyMS, config.HighQueue)

	presentScoringMetrics := 0
	for _, observation := range usable {
		presentScoringMetrics += scoringFieldsPresent(observation.Profile)
		if observation.Profile.SampleCount == nil || *observation.Profile.SampleCount < 0 || *observation.Profile.SampleCount > domain.MaxMonitoringSampleCount {
			return domain.DynamicProfile{}, fmt.Errorf("sampleCount must be between 0 and %d", domain.MaxMonitoringSampleCount)
		}
		count := *observation.Profile.SampleCount
		if profile.TotalSampleCount > int(^uint(0)>>1)-count {
			return domain.DynamicProfile{}, fmt.Errorf("total sampleCount overflows int")
		}
		profile.TotalSampleCount += count
	}
	profile.DataCompleteness = float64(presentScoringMetrics) / (float64(len(usable)) * scoringMetricCount)
	maxFreshAge, err := scaledDuration(window, config.FreshnessWindowCount)
	if err != nil {
		return domain.DynamicProfile{}, fmt.Errorf("freshness duration: %w", err)
	}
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
	if !isFinite(profile.DataCompleteness) || !isFinite(profile.Freshness) ||
		!isFinite(profile.SampleAdequacy) || !isFinite(profile.Confidence) {
		return domain.DynamicProfile{}, fmt.Errorf("derived profile contains a non-finite value")
	}
	return profile, nil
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

func floatStats(values []float64) (domain.MetricStats, error) {
	if len(values) == 0 {
		return domain.MetricStats{}, nil
	}
	sorted := append([]float64(nil), values...)
	for _, value := range sorted {
		if !isFinite(value) {
			return domain.MetricStats{}, fmt.Errorf("input contains a non-finite value")
		}
	}
	sort.Float64s(sorted)
	mean := values[0]
	for index := 1; index < len(values); index++ {
		count := float64(index + 1)
		// A convex incremental mean avoids overflowing an intermediate sum even
		// when every finite observation is close to MaxFloat64.
		mean = mean*(float64(index)/count) + values[index]/count
		if !isFinite(mean) {
			return domain.MetricStats{}, fmt.Errorf("mean calculation produced a non-finite value")
		}
	}
	maximum := sorted[len(sorted)-1]
	// Nearest-rank P95 is simple to reproduce by hand and does not invent an
	// interpolated value that was never observed.
	p95Index := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	p95 := sorted[p95Index]
	return domain.MetricStats{Mean: &mean, Max: &maximum, P95: &p95}, nil
}

func queueTrend(observations []TimedProfile, window time.Duration) (*float64, error) {
	if window <= 0 {
		return nil, fmt.Errorf("window duration must be positive")
	}
	var points []TimedProfile
	for _, observation := range observations {
		if observation.Profile.QueueLength != nil {
			points = append(points, observation)
		}
	}
	if len(points) < 2 {
		return nil, nil
	}
	base := points[0].ObservedAt
	meanX, meanY := 0.0, 0.0
	for index, point := range points {
		x := float64(point.ObservedAt.Sub(base)) / float64(window)
		y := float64(*point.Profile.QueueLength)
		count := float64(index + 1)
		meanX = meanX*(float64(index)/count) + x/count
		meanY = meanY*(float64(index)/count) + y/count
		if !isFinite(meanX) || !isFinite(meanY) {
			return nil, fmt.Errorf("mean calculation produced a non-finite value")
		}
	}
	numerator, denominator := 0.0, 0.0
	for _, point := range points {
		x := float64(point.ObservedAt.Sub(base))/float64(window) - meanX
		y := float64(*point.Profile.QueueLength) - meanY
		numerator += x * y
		denominator += x * x
		if !isFinite(numerator) || !isFinite(denominator) {
			return nil, fmt.Errorf("regression calculation produced a non-finite value")
		}
	}
	if denominator == 0 {
		return nil, nil
	}
	trend := numerator / denominator
	if !isFinite(trend) {
		return nil, fmt.Errorf("trend calculation produced a non-finite value")
	}
	return &trend, nil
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
	if math.Abs(value) > math.MaxFloat64/1_000_000 {
		// Such a magnitude has no representable six-decimal fractional part. Avoid
		// overflowing a finite aggregate solely while formatting it for JSON.
		return value
	}
	return math.Round(value*1_000_000) / 1_000_000
}

func clamp(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}

func validatedWindow(seconds *int) (time.Duration, error) {
	if seconds == nil || *seconds < 1 || *seconds > domain.MaxMonitoringWindowSeconds {
		return 0, fmt.Errorf("windowSeconds must be between 1 and %d", domain.MaxMonitoringWindowSeconds)
	}
	return time.Duration(*seconds) * time.Second, nil
}

func scaledDuration(base time.Duration, ratio float64) (time.Duration, error) {
	value := float64(base) * ratio
	if !isFinite(value) || value <= 0 || value >= float64(math.MaxInt64) {
		return 0, fmt.Errorf("duration scale is outside time.Duration range")
	}
	return time.Duration(value), nil
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
