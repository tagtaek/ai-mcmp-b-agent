package scoring

import (
	"math"
	"reflect"
	"slices"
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

func TestScoreCandidateCalculatesEachPolicyFromTheSameSubScores(t *testing.T) {
	candidate, profile, objective := scoringFixture()
	tests := []struct {
		objective string
		want      float64
	}{
		{domain.ObjectiveBalanced, 0.815},
		{domain.ObjectivePerformance, 0.875},
		{domain.ObjectiveCost, 0.72},
	}
	for _, test := range tests {
		t.Run(test.objective, func(t *testing.T) {
			item, err := ScoreCandidate(candidate, &profile, objective, test.objective)
			if err != nil {
				t.Fatalf("ScoreCandidate() error = %v", err)
			}
			if math.Abs(item.FinalScore-test.want) > 1e-9 {
				t.Fatalf("final score = %.12f, want %.12f", item.FinalScore, test.want)
			}
			assertSubScore(t, "static", item.SubScores.StaticSuitability, 0.8)
			assertSubScore(t, "availability", item.SubScores.Availability, 0.8)
			assertSubScore(t, "performance", item.SubScores.Performance, 1)
			assertSubScore(t, "cost", item.SubScores.CostEfficiency, 0.5)
			assertSubScore(t, "reliability", item.SubScores.Reliability, 0.9)
		})
	}
}

func TestScoreCandidateWithoutDynamicProfileUsesExplicitFallback(t *testing.T) {
	candidate, _, objective := scoringFixture()
	item, err := ScoreCandidate(candidate, nil, objective, domain.ObjectiveBalanced)
	if err != nil {
		t.Fatalf("ScoreCandidate() error = %v", err)
	}
	if !item.FallbackUsed || item.Confidence != 0 || item.DynamicProfile != nil {
		t.Fatalf("fallback/confidence/profile = %v/%v/%v", item.FallbackUsed, item.Confidence, item.DynamicProfile)
	}
	if !slices.Contains(item.Warnings, "MISSING_DYNAMIC_PROFILE") || !slices.Contains(item.Warnings, "STATIC_FALLBACK_USED") {
		t.Fatalf("warnings = %v", item.Warnings)
	}
	if math.Abs(item.FinalScore-0.7) > 1e-9 {
		t.Fatalf("final score = %v, want 0.7 after static/cost renormalization", item.FinalScore)
	}
}

func TestScoreCandidateRenormalizesWhenWholeSubScoresAreMissing(t *testing.T) {
	candidate, _, objective := scoringFixture()
	gpu := 0.2
	profile := domain.DynamicProfile{
		ValidObservationCount: 1,
		DataCompleteness:      0.125,
		GPUUtilization:        domain.MetricStats{Mean: &gpu},
	}
	item, err := ScoreCandidate(candidate, &profile, objective, domain.ObjectiveBalanced)
	if err != nil {
		t.Fatalf("ScoreCandidate() error = %v", err)
	}
	want := (0.30*0.8 + 0.20*0.8 + 0.15*0.5) / (0.30 + 0.20 + 0.15)
	if math.Abs(item.FinalScore-want) > 1e-6 {
		t.Fatalf("final score = %.12f, want %.12f", item.FinalScore, want)
	}
	if item.SubScores.Performance != nil || item.SubScores.Reliability != nil || !item.FallbackUsed {
		t.Fatalf("subscores/fallback = %#v/%v", item.SubScores, item.FallbackUsed)
	}
}

func TestScoreCandidateLowersScoreForHighLoadAndLatencyViolation(t *testing.T) {
	candidate, healthy, objective := scoringFixture()
	highLoad := healthy
	highUtilization := 0.9
	highLoad.CPUUtilization.Mean = &highUtilization
	highLoad.MemoryUtilization.Mean = &highUtilization
	highLoad.GPUUtilization.Mean = &highUtilization
	highLoad.GPUMemoryUtilization.Mean = &highUtilization
	violating := healthy
	violatingLatency := 1_000.0
	violating.LatencyP95MS.P95 = &violatingLatency

	healthyItem, err := ScoreCandidate(candidate, &healthy, objective, domain.ObjectiveBalanced)
	if err != nil {
		t.Fatal(err)
	}
	highLoadItem, err := ScoreCandidate(candidate, &highLoad, objective, domain.ObjectiveBalanced)
	if err != nil {
		t.Fatal(err)
	}
	violatingItem, err := ScoreCandidate(candidate, &violating, objective, domain.ObjectiveBalanced)
	if err != nil {
		t.Fatal(err)
	}
	if highLoadItem.FinalScore >= healthyItem.FinalScore {
		t.Fatalf("high-load score %v must be below healthy score %v", highLoadItem.FinalScore, healthyItem.FinalScore)
	}
	if *violatingItem.SubScores.Performance >= *healthyItem.SubScores.Performance ||
		violatingItem.FinalScore >= healthyItem.FinalScore {
		t.Fatalf("violating/healthy performance and score = %v/%v and %v/%v",
			*violatingItem.SubScores.Performance, *healthyItem.SubScores.Performance,
			violatingItem.FinalScore, healthyItem.FinalScore)
	}
}

func TestScoreCandidateIsDeterministicAndRejectsNonFiniteProfiles(t *testing.T) {
	candidate, profile, objective := scoringFixture()
	first, err := ScoreCandidate(candidate, &profile, objective, domain.ObjectiveBalanced)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ScoreCandidate(candidate, &profile, objective, domain.ObjectiveBalanced)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("identical inputs produced different items:\n%#v\n%#v", first, second)
	}

	nonFinite := profile
	positiveInfinity := math.Inf(1)
	nonFinite.ThroughputRPS.Mean = &positiveInfinity
	if _, err := ScoreCandidate(candidate, &nonFinite, objective, domain.ObjectiveBalanced); err == nil {
		t.Fatal("ScoreCandidate() accepted a non-finite dynamic profile")
	}
}

func scoringFixture() (domain.Candidate, domain.DynamicProfile, domain.ServiceObjective) {
	hourlyCost := 50.0
	headroom, compatibility, overProvisioning := 0.5, 1.0, 0.0
	candidate := domain.Candidate{
		ResourceID: "vm-a",
		Resource:   domain.Resource{HourlyCost: &hourlyCost},
		StaticFeatures: domain.StaticFeatures{
			CPUHeadroom: &headroom, MemoryHeadroom: &headroom,
			GPUCompatibility: &compatibility, OverProvisioning: &overProvisioning,
		},
	}
	utilization, latency, throughput := 0.2, 100.0, 10.0
	failure, success := 0.1, 0.9
	profile := domain.DynamicProfile{
		ValidObservationCount: 1,
		DataCompleteness:      1,
		Freshness:             1,
		SampleAdequacy:        1,
		Confidence:            1,
		CPUUtilization:        domain.MetricStats{Mean: &utilization},
		MemoryUtilization:     domain.MetricStats{Mean: &utilization},
		GPUUtilization:        domain.MetricStats{Mean: &utilization},
		GPUMemoryUtilization:  domain.MetricStats{Mean: &utilization},
		LatencyP95MS:          domain.MetricStats{P95: &latency},
		ThroughputRPS:         domain.MetricStats{Mean: &throughput},
		FailureRate:           domain.MetricStats{Mean: &failure},
		DeploymentSuccessRate: domain.MetricStats{Mean: &success},
	}
	maxLatency, minThroughput, maxCost := 100.0, 10.0, 100.0
	objective := domain.ServiceObjective{
		MaxLatencyMS: &maxLatency, MinThroughputRPS: &minThroughput, MaxHourlyCost: &maxCost,
	}
	return candidate, profile, objective
}

func assertSubScore(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Fatalf("%s subscore = %v, want %v", name, got, want)
	}
}
