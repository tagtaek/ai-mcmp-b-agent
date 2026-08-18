package decision

import (
	"fmt"
	"math"
	"time"

	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
	"ai-mcmp-b-agent/internal/profiling"
)

func DecideScaling(
	current *domain.CurrentDeployment,
	snapshot domain.MonitoringSnapshot,
	objective domain.ServiceObjective,
	config policy.Config,
) (string, []string, error) {
	if err := config.Validate(); err != nil {
		return "", nil, fmt.Errorf("invalid scaling config: %w", err)
	}
	if current == nil || current.DeployedResourceID == "" {
		return domain.DecisionDeploy, []string{"NO_CURRENT_DEPLOYMENT"}, nil
	}
	currentProfile, found := findCurrentProfile(snapshot.Profiles, current.DeployedResourceID)
	if !found {
		// Historical load is evidence about past windows, not the current state.
		// Scaling without a snapshot-time observation can amplify a recovered spike.
		return domain.DecisionKeep, []string{"MISSING_CURRENT_DEPLOYMENT_PROFILE"}, nil
	}
	if !profiling.IsUsableProfile(currentProfile) {
		return domain.DecisionKeep, []string{"NO_USABLE_CURRENT_DEPLOYMENT_PROFILE"}, nil
	}
	if current.LastScaledAt != nil {
		elapsed := snapshot.ObservedAt.Sub(*current.LastScaledAt)
		if elapsed < 0 {
			return "", nil, fmt.Errorf("current.lastScaledAt is in the future")
		}
		if elapsed < config.Cooldown {
			return domain.DecisionKeep, []string{"SCALING_COOLDOWN_ACTIVE"}, nil
		}
	}

	timeline := profiling.UsableTimeline(snapshot, current.DeployedResourceID)
	if len(timeline) == 0 {
		return domain.DecisionKeep, []string{"NO_USABLE_DEPLOYMENT_HISTORY"}, nil
	}
	window, err := monitoringWindow(snapshot.WindowSeconds)
	if err != nil {
		return "", nil, err
	}
	minimumGap, err := scaledDuration(window, config.ContinuityMinRatio)
	if err != nil {
		return "", nil, fmt.Errorf("minimum continuity gap: %w", err)
	}
	maximumGap, err := scaledDuration(window, config.ContinuityMaxRatio)
	if err != nil {
		return "", nil, fmt.Errorf("maximum continuity gap: %w", err)
	}
	if objective.MaxLatencyMS == nil || math.IsNaN(*objective.MaxLatencyMS) || math.IsInf(*objective.MaxLatencyMS, 0) || *objective.MaxLatencyMS <= 0 {
		return "", nil, fmt.Errorf("max latency must be finite and positive")
	}
	latestAge := snapshot.ObservedAt.Sub(timeline[len(timeline)-1].ObservedAt)
	if latestAge < 0 {
		return "", nil, fmt.Errorf("monitoring history contains a future observation")
	}
	if latestAge > maximumGap {
		return domain.DecisionKeep, []string{"LATEST_OBSERVATION_NOT_FRESH"}, nil
	}

	continuous := latestContinuousSuffix(timeline, minimumGap, maximumGap)
	if len(continuous) >= config.ScaleOutWindows && allScaleOut(
		continuous[len(continuous)-config.ScaleOutWindows:],
		*objective.MaxLatencyMS,
		config.HighQueue,
	) {
		return domain.DecisionScaleOut, []string{fmt.Sprintf("SUSTAINED_OVERLOAD_%d_CONTINUOUS_WINDOWS", config.ScaleOutWindows)}, nil
	}
	if len(continuous) >= config.ScaleInWindows && allScaleIn(
		continuous[len(continuous)-config.ScaleInWindows:],
		*objective.MaxLatencyMS,
		config.LowQueue,
	) {
		return domain.DecisionScaleIn, []string{fmt.Sprintf("SUSTAINED_UNDERUTILIZATION_%d_CONTINUOUS_WINDOWS", config.ScaleInWindows)}, nil
	}
	return domain.DecisionKeep, []string{"NO_SCALING_THRESHOLD_MET"}, nil
}

func findCurrentProfile(profiles []domain.MonitoringProfile, resourceID string) (domain.MonitoringProfile, bool) {
	for _, profile := range profiles {
		if profile.ResourceID == resourceID {
			return profile, true
		}
	}
	return domain.MonitoringProfile{}, false
}

func monitoringWindow(seconds *int) (time.Duration, error) {
	if seconds == nil || *seconds < 1 || *seconds > domain.MaxMonitoringWindowSeconds {
		return 0, fmt.Errorf("windowSeconds must be between 1 and %d", domain.MaxMonitoringWindowSeconds)
	}
	// The bound is checked before multiplication so int-to-duration conversion
	// cannot wrap even when this package is called outside OptimizationService.
	return time.Duration(*seconds) * time.Second, nil
}

func scaledDuration(base time.Duration, ratio float64) (time.Duration, error) {
	value := float64(base) * ratio
	if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value >= float64(math.MaxInt64) {
		return 0, fmt.Errorf("duration scale is outside time.Duration range")
	}
	return time.Duration(value), nil
}

func latestContinuousSuffix(timeline []profiling.TimedProfile, minimumGap, maximumGap time.Duration) []profiling.TimedProfile {
	start := len(timeline) - 1
	for start > 0 {
		gap := timeline[start].ObservedAt.Sub(timeline[start-1].ObservedAt)
		if gap < minimumGap || gap > maximumGap {
			break
		}
		start--
	}
	return timeline[start:]
}

func allScaleOut(observations []profiling.TimedProfile, maxLatencyMS float64, highQueue int) bool {
	for _, observation := range observations {
		profile := observation.Profile
		overloaded := (profile.GPUUtilization != nil && *profile.GPUUtilization >= 0.85) ||
			(profile.GPUMemoryUtilization != nil && *profile.GPUMemoryUtilization >= 0.90) ||
			(profile.LatencyP95MS != nil && *profile.LatencyP95MS > maxLatencyMS) ||
			(profile.QueueLength != nil && *profile.QueueLength > highQueue)
		if !overloaded {
			return false
		}
	}
	return true
}

func allScaleIn(observations []profiling.TimedProfile, maxLatencyMS float64, lowQueue int) bool {
	for _, observation := range observations {
		profile := observation.Profile
		// Scale-in requires complete safety evidence. Missing one of these fields
		// produces KEEP instead of risking capacity removal on partial telemetry.
		if profile.GPUUtilization == nil || profile.LatencyP95MS == nil || profile.QueueLength == nil {
			return false
		}
		if *profile.GPUUtilization > 0.30 || *profile.LatencyP95MS > maxLatencyMS || *profile.QueueLength > lowQueue {
			return false
		}
	}
	return true
}
