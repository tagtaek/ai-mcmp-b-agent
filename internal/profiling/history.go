package profiling

import (
	"sort"
	"time"

	"ai-mcmp-b-agent/internal/domain"
)

type TimedProfile struct {
	ObservedAt time.Time
	Profile    domain.MonitoringProfile
}

func Timelines(snapshot domain.MonitoringSnapshot) map[string][]TimedProfile {
	result := make(map[string][]TimedProfile)
	for _, observation := range snapshot.History {
		result[observation.ResourceID] = append(result[observation.ResourceID], TimedProfile{
			ObservedAt: observation.ObservedAt,
			Profile:    observation.MonitoringProfile,
		})
	}
	for _, profile := range snapshot.Profiles {
		result[profile.ResourceID] = append(result[profile.ResourceID], TimedProfile{
			ObservedAt: snapshot.ObservedAt,
			Profile:    profile,
		})
	}
	for resourceID := range result {
		sort.Slice(result[resourceID], func(i, j int) bool {
			return result[resourceID][i].ObservedAt.Before(result[resourceID][j].ObservedAt)
		})
	}
	return result
}

func UsableTimeline(snapshot domain.MonitoringSnapshot, resourceID string) []TimedProfile {
	all := Timelines(snapshot)[resourceID]
	result := make([]TimedProfile, 0, len(all))
	for _, observation := range all {
		if !IsUsableProfile(observation.Profile) {
			continue
		}
		result = append(result, observation)
	}
	return result
}

func IsUsableProfile(profile domain.MonitoringProfile) bool {
	return profile.Stale != nil && !*profile.Stale && hasAnyMetric(profile)
}

func hasAnyMetric(profile domain.MonitoringProfile) bool {
	return profile.CPUUtilization != nil ||
		profile.MemoryUtilization != nil ||
		profile.GPUUtilization != nil ||
		profile.GPUMemoryUtilization != nil ||
		profile.LatencyP95MS != nil ||
		profile.ThroughputRPS != nil ||
		profile.QueueLength != nil ||
		profile.FailureRate != nil ||
		profile.DeploymentSuccessRate != nil
}
