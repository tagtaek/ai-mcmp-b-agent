package decision

import (
	"strings"
	"testing"
	"time"

	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
	"ai-mcmp-b-agent/internal/profiling"
)

const deployedResourceID = "vm-current"

func TestDecideScalingCoreWindowPolicies(t *testing.T) {
	tests := []struct {
		name     string
		profiles []domain.MonitoringProfile
		want     string
	}{
		{"two overloaded windows keep", repeatProfiles(2, overloadedProfile), domain.DecisionKeep},
		{"three overloaded windows scale out", repeatProfiles(3, overloadedProfile), domain.DecisionScaleOut},
		{"four underutilized windows keep", repeatProfiles(4, underutilizedProfile), domain.DecisionKeep},
		{"five underutilized windows scale in", repeatProfiles(5, underutilizedProfile), domain.DecisionScaleIn},
		{"latest spike keeps", []domain.MonitoringProfile{normalProfile(), normalProfile(), overloadedProfile()}, domain.DecisionKeep},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			decision, _, err := DecideScaling(currentDeployment(nil), snapshotFromProfiles(test.profiles), objective(), policy.DefaultConfig())
			if err != nil {
				t.Fatalf("DecideScaling() error = %v", err)
			}
			if decision != test.want {
				t.Fatalf("decision = %s, want %s", decision, test.want)
			}
		})
	}
}

func TestDecideScalingWithoutCurrentDeploymentDeploys(t *testing.T) {
	decision, reasons, err := DecideScaling(nil, snapshotFromProfiles(nil), objective(), policy.DefaultConfig())
	if err != nil {
		t.Fatalf("DecideScaling() error = %v", err)
	}
	if decision != domain.DecisionDeploy || len(reasons) != 1 || reasons[0] != "NO_CURRENT_DEPLOYMENT" {
		t.Fatalf("decision/reasons = %s/%v", decision, reasons)
	}
}

func TestDecideScalingWithoutCurrentProfileKeepsDespiteOverloadedHistory(t *testing.T) {
	snapshot := snapshotFromProfiles(nil)
	for index := 3; index >= 1; index-- {
		snapshot.History = append(snapshot.History, domain.MonitoringObservation{
			MonitoringProfile: overloadedProfile(),
			ObservedAt:        snapshot.ObservedAt.Add(-time.Duration(index) * 5 * time.Minute),
		})
	}
	snapshot.Profiles = []domain.MonitoringProfile{profileFor("vm-other", 0.95, 700, 20)}

	decision, reasons, err := DecideScaling(currentDeployment(nil), snapshot, objective(), policy.DefaultConfig())
	if err != nil {
		t.Fatalf("DecideScaling() error = %v", err)
	}
	if decision != domain.DecisionKeep || len(reasons) != 1 || reasons[0] != "MISSING_CURRENT_DEPLOYMENT_PROFILE" {
		t.Fatalf("decision/reasons = %s/%v", decision, reasons)
	}
}

func TestDecideScalingDoesNotUseHistoryWhenCurrentProfileIsUnusable(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*domain.MonitoringProfile)
	}{
		{"stale current profile", func(profile *domain.MonitoringProfile) { stale := true; profile.Stale = &stale }},
		{"metricless current profile", func(profile *domain.MonitoringProfile) {
			profile.GPUUtilization = nil
			profile.LatencyP95MS = nil
			profile.QueueLength = nil
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profiles := repeatProfiles(4, overloadedProfile)
			test.mutate(&profiles[len(profiles)-1])
			decision, reasons, err := DecideScaling(currentDeployment(nil), snapshotFromProfiles(profiles), objective(), policy.DefaultConfig())
			if err != nil {
				t.Fatalf("DecideScaling() error = %v", err)
			}
			if decision != domain.DecisionKeep || len(reasons) != 1 || reasons[0] != "NO_USABLE_CURRENT_DEPLOYMENT_PROFILE" {
				t.Fatalf("decision/reasons = %s/%v", decision, reasons)
			}
		})
	}
}

func TestDecideScalingRejectsWindowAboveGuardrailBeforeDurationConversion(t *testing.T) {
	snapshot := snapshotFromProfiles(repeatProfiles(3, overloadedProfile))
	above := domain.MaxMonitoringWindowSeconds + 1
	snapshot.WindowSeconds = &above
	_, _, err := DecideScaling(currentDeployment(nil), snapshot, objective(), policy.DefaultConfig())
	if err == nil || !strings.Contains(err.Error(), "windowSeconds") {
		t.Fatalf("DecideScaling() error = %v, want window guardrail error", err)
	}
}

func TestDecideScalingCooldownBoundaryUsesSnapshotTime(t *testing.T) {
	snapshot := snapshotFromProfiles(repeatProfiles(3, overloadedProfile))
	tests := []struct {
		name    string
		elapsed time.Duration
		want    string
	}{
		{"599 seconds keeps", 599 * time.Second, domain.DecisionKeep},
		{"600 seconds evaluates overload", 600 * time.Second, domain.DecisionScaleOut},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			lastScaled := snapshot.ObservedAt.Add(-test.elapsed)
			decision, _, err := DecideScaling(currentDeployment(&lastScaled), snapshot, objective(), policy.DefaultConfig())
			if err != nil {
				t.Fatalf("DecideScaling() error = %v", err)
			}
			if decision != test.want {
				t.Fatalf("decision = %s, want %s", decision, test.want)
			}
		})
	}
}

func TestDecideScalingRejectsFutureLastScaledAt(t *testing.T) {
	snapshot := snapshotFromProfiles(repeatProfiles(3, overloadedProfile))
	future := snapshot.ObservedAt.Add(time.Second)
	_, _, err := DecideScaling(currentDeployment(&future), snapshot, objective(), policy.DefaultConfig())
	if err == nil || !strings.Contains(err.Error(), "future") {
		t.Fatalf("DecideScaling() error = %v, want future timestamp error", err)
	}
}

func TestScalingThresholdEquality(t *testing.T) {
	maxLatency := 500.0
	highQueue, lowQueue := 10, 1
	tests := []struct {
		name     string
		profile  domain.MonitoringProfile
		scaleOut bool
		scaleIn  bool
	}{
		{"gpu scale-out equality", profileFor(deployedResourceID, 0.85, 400, 2), true, false},
		{"gpu memory scale-out equality", profileWithGPUMemory(0.90), true, false},
		{"latency equality is not overload", profileFor(deployedResourceID, 0.50, maxLatency, 2), false, false},
		{"queue equality is not overload", profileFor(deployedResourceID, 0.50, 400, highQueue), false, false},
		{"scale-in equalities are safe", profileFor(deployedResourceID, 0.30, maxLatency, lowQueue), false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			observations := []profiling.TimedProfile{{ObservedAt: fixedEvaluationTime(), Profile: test.profile}}
			if got := allScaleOut(observations, maxLatency, highQueue); got != test.scaleOut {
				t.Fatalf("allScaleOut() = %v, want %v", got, test.scaleOut)
			}
			if got := allScaleIn(observations, maxLatency, lowQueue); got != test.scaleIn {
				t.Fatalf("allScaleIn() = %v, want %v", got, test.scaleIn)
			}
		})
	}
}

func TestDecideScalingKeepsWhenScaleInSafetyMetricIsMissing(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*domain.MonitoringProfile)
	}{
		{"gpu", func(profile *domain.MonitoringProfile) { profile.GPUUtilization = nil }},
		{"latency", func(profile *domain.MonitoringProfile) { profile.LatencyP95MS = nil }},
		{"queue", func(profile *domain.MonitoringProfile) { profile.QueueLength = nil }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			profiles := repeatProfiles(5, underutilizedProfile)
			test.mutate(&profiles[len(profiles)-1])
			decision, _, err := DecideScaling(currentDeployment(nil), snapshotFromProfiles(profiles), objective(), policy.DefaultConfig())
			if err != nil {
				t.Fatalf("DecideScaling() error = %v", err)
			}
			if decision != domain.DecisionKeep {
				t.Fatalf("decision = %s, want KEEP", decision)
			}
		})
	}
}

func snapshotFromProfiles(profiles []domain.MonitoringProfile) domain.MonitoringSnapshot {
	window := 300
	snapshot := domain.MonitoringSnapshot{
		SchemaVersion: domain.SchemaVersion1,
		ObservedAt:    fixedEvaluationTime(),
		WindowSeconds: &window,
		Profiles:      []domain.MonitoringProfile{},
	}
	if len(profiles) == 0 {
		return snapshot
	}
	for index := 0; index < len(profiles)-1; index++ {
		profile := profiles[index]
		profile.ResourceID = deployedResourceID
		snapshot.History = append(snapshot.History, domain.MonitoringObservation{
			MonitoringProfile: profile,
			ObservedAt:        snapshot.ObservedAt.Add(-time.Duration(len(profiles)-1-index) * 5 * time.Minute),
		})
	}
	current := profiles[len(profiles)-1]
	current.ResourceID = deployedResourceID
	snapshot.Profiles = []domain.MonitoringProfile{current}
	return snapshot
}

func repeatProfiles(count int, factory func() domain.MonitoringProfile) []domain.MonitoringProfile {
	result := make([]domain.MonitoringProfile, count)
	for index := range result {
		result[index] = factory()
	}
	return result
}

func currentDeployment(lastScaledAt *time.Time) *domain.CurrentDeployment {
	replicas := 1
	return &domain.CurrentDeployment{
		SchemaVersion: domain.SchemaVersion1, DeployedResourceID: deployedResourceID,
		ReplicaCount: &replicas, LastScaledAt: lastScaledAt,
	}
}

func objective() domain.ServiceObjective {
	maxLatency, minThroughput, maxCost := 500.0, 10.0, 3.0
	return domain.ServiceObjective{MaxLatencyMS: &maxLatency, MinThroughputRPS: &minThroughput, MaxHourlyCost: &maxCost}
}

func overloadedProfile() domain.MonitoringProfile {
	return profileFor(deployedResourceID, 0.90, 650, 12)
}

func underutilizedProfile() domain.MonitoringProfile {
	return profileFor(deployedResourceID, 0.30, 500, 1)
}

func normalProfile() domain.MonitoringProfile {
	return profileFor(deployedResourceID, 0.50, 400, 2)
}

func profileFor(resourceID string, gpu, latency float64, queue int) domain.MonitoringProfile {
	samples, stale := 100, false
	return domain.MonitoringProfile{
		ResourceID: resourceID, GPUUtilization: &gpu, LatencyP95MS: &latency,
		QueueLength: &queue, SampleCount: &samples, Stale: &stale,
	}
}

func profileWithGPUMemory(gpuMemory float64) domain.MonitoringProfile {
	profile := profileFor(deployedResourceID, 0.50, 400, 2)
	profile.GPUMemoryUtilization = &gpuMemory
	return profile
}

func fixedEvaluationTime() time.Time {
	return time.Date(2026, 8, 14, 10, 0, 0, 0, time.UTC)
}
