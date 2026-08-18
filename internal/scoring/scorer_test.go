package scoring

import (
	"math"
	"testing"

	"ai-mcmp-b-agent/internal/domain"
)

func TestAvailabilityRenormalizesOnlyPresentDynamicMetrics(t *testing.T) {
	gpu := 0.45
	profile := domain.DynamicProfile{GPUUtilization: domain.MetricStats{Mean: &gpu}}
	got := availability(profile)
	if got == nil || math.Abs(*got-0.55) > 1e-9 {
		t.Fatalf("availability() = %v, want 0.55", got)
	}
}

func TestPerformanceAppliesExplicitLatencyViolationPenalty(t *testing.T) {
	maxLatency, throughputTarget := 500.0, 10.0
	objective := domain.ServiceObjective{MaxLatencyMS: &maxLatency, MinThroughputRPS: &throughputTarget}
	healthyLatency, violatingLatency, throughput := 400.0, 1000.0, 12.0
	healthy := domain.DynamicProfile{
		LatencyP95MS:  domain.MetricStats{P95: &healthyLatency},
		ThroughputRPS: domain.MetricStats{Mean: &throughput},
	}
	violating := domain.DynamicProfile{
		LatencyP95MS:  domain.MetricStats{P95: &violatingLatency},
		ThroughputRPS: domain.MetricStats{Mean: &throughput},
	}
	if *performance(violating, objective) >= *performance(healthy, objective) {
		t.Fatalf("violating performance = %v, healthy = %v", *performance(violating, objective), *performance(healthy, objective))
	}
}

func TestRankingUsesRawScoreThenResourceIDForDeterministicTies(t *testing.T) {
	items := []domain.RankingItem{
		{ResourceID: "vm-b", FinalScore: 0.8, RawFinalScore: 0.8000002},
		{ResourceID: "vm-a", FinalScore: 0.8, RawFinalScore: 0.8000002},
		{ResourceID: "vm-c", FinalScore: 0.8, RawFinalScore: 0.8000001},
	}
	Rank(items)
	want := []string{"vm-a", "vm-b", "vm-c"}
	for index := range want {
		if items[index].ResourceID != want[index] || items[index].Rank != index+1 {
			t.Fatalf("rank[%d] = %#v, want resource %s rank %d", index, items[index], want[index], index+1)
		}
	}
}
