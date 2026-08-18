package service

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"ai-mcmp-b-agent/internal/adapter"
	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
)

func TestNormalFixturePreservesExpectedPolicyRankings(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_normal.json")
	tests := []struct {
		objective string
		winner    string
	}{
		{domain.ObjectiveBalanced, "vm-a"},
		{domain.ObjectivePerformance, "vm-a"},
		{domain.ObjectiveCost, "vm-b"},
	}
	for _, test := range tests {
		t.Run(test.objective, func(t *testing.T) {
			input := candidates
			input.Requirement.Objective = test.objective
			result, err := Optimize(input, monitoring, nil, policy.DefaultConfig())
			if err != nil {
				t.Fatalf("Optimize() error = %v", err)
			}
			if result.Decision != domain.DecisionDeploy || result.Ranking[0].ResourceID != test.winner {
				t.Fatalf("decision/winner = %s/%s, want DEPLOY/%s", result.Decision, result.Ranking[0].ResourceID, test.winner)
			}
		})
	}
}

func TestPartialTelemetryRenormalizesWeightsAndMarksFallbackWithoutHiddenPenalty(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_partial.json")
	current := fixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	result, err := Optimize(candidates, monitoring, &current, policy.DefaultConfig())
	if err != nil {
		t.Fatalf("Optimize() error = %v", err)
	}
	winner := result.Ranking[0]
	if winner.ResourceID != "vm-e" || !winner.FallbackUsed || !result.FallbackUsed {
		t.Fatalf("winner/fallback = %s/%v/%v, want vm-e/true/true", winner.ResourceID, winner.FallbackUsed, result.FallbackUsed)
	}
	if !slices.Contains(winner.Warnings, "MISSING_DYNAMIC_PROFILE") || !slices.Contains(winner.Warnings, "STATIC_FALLBACK_USED") {
		t.Fatalf("warnings = %v", winner.Warnings)
	}
	if math.Abs(winner.FinalScore-0.782222) > 1e-6 {
		t.Fatalf("final score = %.9f, want 0.782222 without a missing-data penalty", winner.FinalScore)
	}
	if math.Abs(winner.Confidence-0.52) > 1e-9 || result.Confidence != winner.Confidence {
		t.Fatalf("winner/decision confidence = %v/%v, want 0.52 and equal", winner.Confidence, result.Confidence)
	}
}

func TestScalingFixturesGuaranteeSustainedAndConservativeDecisions(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	current := fixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	tests := []struct {
		name       string
		monitoring string
		want       string
	}{
		{"normal load keeps capacity", "../../fixtures/monitoring_normal.json", domain.DecisionKeep},
		{"three continuous overload windows scale out", "../../fixtures/monitoring_overloaded.json", domain.DecisionScaleOut},
		{"five continuous underutilized windows scale in", "../../fixtures/monitoring_underutilized.json", domain.DecisionScaleIn},
		{"stale window breaks overload continuity", "../../fixtures/monitoring_stale.json", domain.DecisionKeep},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			monitoring := fixture[domain.MonitoringSnapshot](t, test.monitoring)
			result, err := Optimize(candidates, monitoring, &current, policy.DefaultConfig())
			if err != nil {
				t.Fatalf("Optimize() error = %v", err)
			}
			if result.Decision != test.want {
				t.Fatalf("decision = %s, want %s", result.Decision, test.want)
			}
		})
	}
}

func TestScalingUsesOnlyCurrentlyDeployedResourceHistory(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_overloaded.json")
	current := fixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	monitoring.Profiles = []domain.MonitoringProfile{monitoring.Profiles[1]}
	for index := range monitoring.Profiles {
		monitoring.Profiles[index].ResourceID = "vm-a"
	}
	for index := range monitoring.History {
		monitoring.History[index].ResourceID = "vm-a"
	}
	result, err := Optimize(candidates, monitoring, &current, policy.DefaultConfig())
	if err != nil {
		t.Fatalf("Optimize() error = %v", err)
	}
	if result.Decision != domain.DecisionKeep || result.DecisionReasons[0] != "MISSING_CURRENT_DEPLOYMENT_PROFILE" {
		t.Fatalf("decision/reason = %s/%v, want KEEP/missing current deployment profile", result.Decision, result.DecisionReasons)
	}
}

func TestMissingCurrentDeploymentProfileKeepsButStillRanksCandidates(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_overloaded.json")
	current := fixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	monitoring.Profiles = slices.DeleteFunc(monitoring.Profiles, func(profile domain.MonitoringProfile) bool {
		return profile.ResourceID == current.DeployedResourceID
	})
	overloaded := monitoring.History[0]
	overloaded.ObservedAt = monitoring.ObservedAt.Add(-15 * time.Minute)
	monitoring.History = append([]domain.MonitoringObservation{overloaded}, monitoring.History...)

	result, err := Optimize(candidates, monitoring, &current, policy.DefaultConfig())
	if err != nil {
		t.Fatalf("Optimize() error = %v", err)
	}
	if result.Decision != domain.DecisionKeep || result.DecisionReasons[0] != "MISSING_CURRENT_DEPLOYMENT_PROFILE" {
		t.Fatalf("decision/reasons = %s/%v", result.Decision, result.DecisionReasons)
	}
	if len(result.Ranking) != len(candidates.Candidates) || result.Ranking[0].ResourceID == "" {
		t.Fatalf("ranking was not completed: %#v", result.Ranking)
	}
}

func TestScalingRejectsAWindowGapInsteadOfBridgingOverloadHistory(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_overloaded.json")
	current := fixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	monitoring.History[0].ObservedAt = monitoring.History[0].ObservedAt.Add(-10 * time.Minute)
	result, err := Optimize(candidates, monitoring, &current, policy.DefaultConfig())
	if err != nil {
		t.Fatalf("Optimize() error = %v", err)
	}
	if result.Decision != domain.DecisionKeep {
		t.Fatalf("decision = %s, want KEEP for discontinuous history", result.Decision)
	}
}

func TestSingleLatestOverloadSpikeKeepsCapacity(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_overloaded.json")
	current := fixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	for index := range monitoring.History {
		setNormalLoad(&monitoring.History[index].MonitoringProfile)
	}
	result, err := Optimize(candidates, monitoring, &current, policy.DefaultConfig())
	if err != nil {
		t.Fatalf("Optimize() error = %v", err)
	}
	if result.Decision != domain.DecisionKeep {
		t.Fatalf("decision = %s, want KEEP for one spike", result.Decision)
	}
}

func TestCooldownBlocksOtherwiseValidScaleOut(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_overloaded.json")
	current := fixture[domain.CurrentDeployment](t, "../../fixtures/current_deployment.json")
	recent := monitoring.ObservedAt.Add(-5 * time.Minute)
	current.LastScaledAt = &recent
	result, err := Optimize(candidates, monitoring, &current, policy.DefaultConfig())
	if err != nil {
		t.Fatalf("Optimize() error = %v", err)
	}
	if result.Decision != domain.DecisionKeep || result.DecisionReasons[0] != "SCALING_COOLDOWN_ACTIVE" {
		t.Fatalf("decision/reason = %s/%v", result.Decision, result.DecisionReasons)
	}
}

func TestSameInputProducesByteIdenticalJSON(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_normal.json")
	first, err := Optimize(candidates, monitoring, nil, policy.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	second, err := Optimize(candidates, monitoring, nil, policy.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatal("Optimize() results differ for identical input")
	}
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("encoded JSON differs for identical input")
	}
}

func TestEmptyCandidateSetReturnsExplicitDecision(t *testing.T) {
	candidates := fixture[domain.FeasibleCandidateSet](t, "../../fixtures/candidates.json")
	candidates.Candidates = []domain.Candidate{}
	monitoring := fixture[domain.MonitoringSnapshot](t, "../../fixtures/monitoring_normal.json")
	result, err := Optimize(candidates, monitoring, nil, policy.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if result.Decision != domain.DecisionNoFeasibleCandidate || len(result.Ranking) != 0 || result.Confidence != 0 {
		t.Fatalf("result = %#v", result)
	}
}

func fixture[T any](t *testing.T, path string) T {
	t.Helper()
	value, err := adapter.DecodeFile[T](path)
	if err != nil {
		t.Fatalf("DecodeFile(%s) error = %v", path, err)
	}
	return value
}

func setNormalLoad(profile *domain.MonitoringProfile) {
	gpu, gpuMemory, latency := 0.50, 0.50, 350.0
	queue := 2
	profile.GPUUtilization = &gpu
	profile.GPUMemoryUtilization = &gpuMemory
	profile.LatencyP95MS = &latency
	profile.QueueLength = &queue
}
