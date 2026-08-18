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

func TestPolicyConfigRejectsNonFiniteRatios(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"NaN continuity minimum", func(config *Config) { config.ContinuityMinRatio = math.NaN() }},
		{"infinite continuity maximum", func(config *Config) { config.ContinuityMaxRatio = math.Inf(1) }},
		{"NaN freshness window count", func(config *Config) { config.FreshnessWindowCount = math.NaN() }},
		{"infinite freshness window count", func(config *Config) { config.FreshnessWindowCount = math.Inf(1) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			config := DefaultConfig()
			test.mutate(&config)
			if err := config.Validate(); err == nil {
				t.Fatal("Config.Validate() accepted a non-finite ratio")
			}
		})
	}
}
