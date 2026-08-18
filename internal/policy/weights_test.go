package policy

import (
	"math"
	"testing"

	"ai-mcmp-b-agent/internal/domain"
)

func TestPolicyWeightsSumToOneWithinExplicitTolerance(t *testing.T) {
	objectives := []string{domain.ObjectiveBalanced, domain.ObjectivePerformance, domain.ObjectiveCost}
	for _, objective := range objectives {
		t.Run(objective, func(t *testing.T) {
			weights, err := Weights(objective)
			if err != nil {
				t.Fatalf("Weights() error = %v", err)
			}
			if difference := math.Abs(weights.Sum() - 1); difference > WeightTolerance {
				t.Fatalf("weight sum difference = %g, tolerance = %g", difference, WeightTolerance)
			}
		})
	}
}

func TestDefaultPolicyConfigKeepsScaleInMoreConservativeThanScaleOut(t *testing.T) {
	config := DefaultConfig()
	if err := config.Validate(); err != nil {
		t.Fatalf("DefaultConfig().Validate() error = %v", err)
	}
	if config.ScaleInWindows <= config.ScaleOutWindows {
		t.Fatalf("scale-in windows = %d, want more than scale-out windows = %d", config.ScaleInWindows, config.ScaleOutWindows)
	}
}
