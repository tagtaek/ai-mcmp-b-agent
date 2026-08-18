package service

import (
	"fmt"

	"ai-mcmp-b-agent/internal/decision"
	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
	"ai-mcmp-b-agent/internal/profiling"
	"ai-mcmp-b-agent/internal/scoring"
	"ai-mcmp-b-agent/internal/validation"
)

func Optimize(
	candidates domain.FeasibleCandidateSet,
	monitoring domain.MonitoringSnapshot,
	current *domain.CurrentDeployment,
	config policy.Config,
) (domain.OptimizationDecision, error) {
	if err := config.Validate(); err != nil {
		return domain.OptimizationDecision{}, fmt.Errorf("validate policy config: %w", err)
	}
	if err := validation.CandidateSet(candidates); err != nil {
		return domain.OptimizationDecision{}, fmt.Errorf("validate candidates: %w", err)
	}
	if err := validation.Monitoring(monitoring); err != nil {
		return domain.OptimizationDecision{}, fmt.Errorf("validate monitoring: %w", err)
	}
	if err := validation.CurrentDeployment(current, monitoring.ObservedAt); err != nil {
		return domain.OptimizationDecision{}, fmt.Errorf("validate current deployment: %w", err)
	}

	shape := recommendedShape(candidates.Requirement.HardConstraints)
	if len(candidates.Candidates) == 0 {
		return domain.OptimizationDecision{
			SchemaVersion:    domain.SchemaVersion1,
			RequestID:        candidates.RequestID,
			Decision:         domain.DecisionNoFeasibleCandidate,
			RecommendedShape: shape,
			Ranking:          []domain.RankingItem{},
			Policy:           domain.PolicyDescriptor{Name: candidates.Requirement.Objective, Version: domain.SchemaVersion1},
			Confidence:       0,
			FallbackUsed:     false,
			DecisionReasons:  []string{"EMPTY_FEASIBLE_CANDIDATE_SET"},
		}, nil
	}

	profiles, err := profiling.BuildAll(monitoring, candidates.Requirement.ServiceObjective, config)
	if err != nil {
		return domain.OptimizationDecision{}, fmt.Errorf("build dynamic profiles: %w", err)
	}
	ranking := make([]domain.RankingItem, 0, len(candidates.Candidates))
	for _, candidate := range candidates.Candidates {
		var profile *domain.DynamicProfile
		if value, exists := profiles[candidate.ResourceID]; exists {
			copy := value
			profile = &copy
		}
		item, err := scoring.ScoreCandidate(candidate, profile, candidates.Requirement.ServiceObjective, candidates.Requirement.Objective)
		if err != nil {
			return domain.OptimizationDecision{}, err
		}
		ranking = append(ranking, item)
	}
	scoring.Rank(ranking)

	operation, reasons, err := decision.DecideScaling(current, monitoring, candidates.Requirement.ServiceObjective, config)
	if err != nil {
		return domain.OptimizationDecision{}, fmt.Errorf("decide scaling: %w", err)
	}
	return domain.OptimizationDecision{
		SchemaVersion:    domain.SchemaVersion1,
		RequestID:        candidates.RequestID,
		Decision:         operation,
		RecommendedShape: shape,
		Ranking:          ranking,
		Policy:           domain.PolicyDescriptor{Name: candidates.Requirement.Objective, Version: domain.SchemaVersion1},
		Confidence:       ranking[0].Confidence,
		FallbackUsed:     ranking[0].FallbackUsed,
		DecisionReasons:  reasons,
	}, nil
}

func recommendedShape(hard domain.HardConstraints) domain.RecommendedShape {
	acceleratorType := "NONE"
	if *hard.GPUCount > 0 {
		acceleratorType = "NVIDIA_GPU"
	}
	return domain.RecommendedShape{
		NodeCount:              1,
		MinCPUCores:            *hard.MinCPUCores,
		MinMemoryGB:            *hard.MinMemoryGB,
		AcceleratorType:        acceleratorType,
		AcceleratorCount:       *hard.GPUCount,
		MinAcceleratorMemoryGB: *hard.MinGPUMemoryGB,
	}
}
