package decision

import (
	"fmt"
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
	if current == nil || current.DeployedResourceID == "" {
		return domain.DecisionDeploy, []string{"NO_CURRENT_DEPLOYMENT"}, nil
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
	window := time.Duration(*snapshot.WindowSeconds) * time.Second
	minimumGap := time.Duration(float64(window) * config.ContinuityMinRatio)
	maximumGap := time.Duration(float64(window) * config.ContinuityMaxRatio)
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
