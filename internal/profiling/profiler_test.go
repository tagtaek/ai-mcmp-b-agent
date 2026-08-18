package profiling

import (
	"math"
	"testing"
	"time"

	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
)

func TestDynamicProfilerSortsHistoryExcludesStaleAndBuildsStatistics(t *testing.T) {
	base := mustTime(t, "2026-08-14T10:00:00Z")
	window := 300
	maxLatency, minThroughput, maxCost := 500.0, 10.0, 3.0
	snapshot := domain.MonitoringSnapshot{
		SchemaVersion: domain.SchemaVersion1,
		ObservedAt:    base,
		WindowSeconds: &window,
		Profiles:      []domain.MonitoringProfile{profile("vm-a", 0.8, 8, 100, false)},
		History: []domain.MonitoringObservation{
			observation("vm-a", base.Add(-5*time.Minute), 0.6, 4, 50, false),
			observation("vm-a", base.Add(-10*time.Minute), 0.2, 0, 50, false),
			observation("vm-a", base.Add(-15*time.Minute), 0.95, 20, 50, true),
		},
	}
	objective := domain.ServiceObjective{MaxLatencyMS: &maxLatency, MinThroughputRPS: &minThroughput, MaxHourlyCost: &maxCost}

	profiles := BuildAll(snapshot, objective, policy.DefaultConfig())
	got := profiles["vm-a"]
	if got.ValidObservationCount != 3 || got.ExcludedStaleCount != 1 {
		t.Fatalf("observation counts = valid %d stale %d, want 3 and 1", got.ValidObservationCount, got.ExcludedStaleCount)
	}
	assertClose(t, "gpu mean", *got.GPUUtilization.Mean, (0.2+0.6+0.8)/3)
	assertClose(t, "gpu max", *got.GPUUtilization.Max, 0.8)
	assertClose(t, "gpu p95", *got.GPUUtilization.P95, 0.8)
	assertClose(t, "queue trend", *got.QueueTrendPerWindow, 4)
	assertClose(t, "saturation ratio", *got.SaturationRatio, 0)
	if got.Freshness != 1 || got.SampleAdequacy != 1 {
		t.Fatalf("freshness/sample adequacy = %v/%v, want 1/1", got.Freshness, got.SampleAdequacy)
	}
	if got.Confidence <= 0 || got.Confidence > 1 {
		t.Fatalf("confidence = %v, want in (0,1]", got.Confidence)
	}
}

func TestTimelinesSortEachResourceByTimestamp(t *testing.T) {
	base := mustTime(t, "2026-08-14T10:00:00Z")
	window := 300
	snapshot := domain.MonitoringSnapshot{
		ObservedAt:    base,
		WindowSeconds: &window,
		Profiles:      []domain.MonitoringProfile{profile("vm-a", 0.5, 1, 1, false)},
		History: []domain.MonitoringObservation{
			observation("vm-a", base.Add(-5*time.Minute), 0.4, 1, 1, false),
			observation("vm-a", base.Add(-15*time.Minute), 0.2, 1, 1, false),
		},
	}
	timeline := Timelines(snapshot)["vm-a"]
	for index := 1; index < len(timeline); index++ {
		if !timeline[index-1].ObservedAt.Before(timeline[index].ObservedAt) {
			t.Fatalf("timeline is not strictly ascending at index %d", index)
		}
	}
}

func profile(resourceID string, gpu float64, queue, samples int, stale bool) domain.MonitoringProfile {
	cpu, memory, gpuMemory := gpu, gpu, gpu
	latency, throughput := 300.0, 12.0
	failure, success := 0.01, 0.99
	return domain.MonitoringProfile{
		ResourceID:     resourceID,
		CPUUtilization: &cpu, MemoryUtilization: &memory,
		GPUUtilization: &gpu, GPUMemoryUtilization: &gpuMemory,
		LatencyP95MS: &latency, ThroughputRPS: &throughput,
		QueueLength: &queue, FailureRate: &failure, DeploymentSuccessRate: &success,
		SampleCount: &samples, Stale: &stale,
	}
}

func observation(resourceID string, at time.Time, gpu float64, queue, samples int, stale bool) domain.MonitoringObservation {
	return domain.MonitoringObservation{MonitoringProfile: profile(resourceID, gpu, queue, samples, stale), ObservedAt: at}
}

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	result, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func assertClose(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %.12f, want %.12f", name, got, want)
	}
}
