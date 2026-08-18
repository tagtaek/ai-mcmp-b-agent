package policy

import (
	"fmt"
	"math"
	"time"

	"ai-mcmp-b-agent/internal/domain"
)

const WeightTolerance = 1e-9

type ScoreWeights struct {
	StaticSuitability float64
	Availability      float64
	Performance       float64
	CostEfficiency    float64
	Reliability       float64
}

func (w ScoreWeights) Sum() float64 {
	return w.StaticSuitability + w.Availability + w.Performance + w.CostEfficiency + w.Reliability
}

var scoreWeights = map[string]ScoreWeights{
	domain.ObjectiveBalanced: {
		StaticSuitability: 0.30, Availability: 0.20, Performance: 0.25,
		CostEfficiency: 0.15, Reliability: 0.10,
	},
	domain.ObjectivePerformance: {
		StaticSuitability: 0.20, Availability: 0.25, Performance: 0.40,
		CostEfficiency: 0.05, Reliability: 0.10,
	},
	domain.ObjectiveCost: {
		StaticSuitability: 0.20, Availability: 0.15, Performance: 0.15,
		CostEfficiency: 0.40, Reliability: 0.10,
	},
}

func Weights(objective string) (ScoreWeights, error) {
	weights, ok := scoreWeights[objective]
	if !ok {
		return ScoreWeights{}, fmt.Errorf("unsupported objective %q", objective)
	}
	if math.Abs(weights.Sum()-1.0) > WeightTolerance {
		return ScoreWeights{}, fmt.Errorf("%s policy weights sum to %.17g, want 1 within %g", objective, weights.Sum(), WeightTolerance)
	}
	return weights, nil
}

type Config struct {
	HighQueue            int
	LowQueue             int
	ScaleOutWindows      int
	ScaleInWindows       int
	Cooldown             time.Duration
	ContinuityMinRatio   float64
	ContinuityMaxRatio   float64
	FreshnessWindowCount float64
	MinSampleCount       int
}

func DefaultConfig() Config {
	return Config{
		HighQueue: 10, LowQueue: 1,
		ScaleOutWindows: 3, ScaleInWindows: 5,
		Cooldown: 600 * time.Second,
		// Both a lower and upper bound are intentional: several measurements
		// taken inside one window must not masquerade as sustained load.
		ContinuityMinRatio: 0.8, ContinuityMaxRatio: 1.2,
		FreshnessWindowCount: 2.0,
		MinSampleCount:       100,
	}
}

func (c Config) Validate() error {
	if c.HighQueue < 0 || c.LowQueue < 0 || c.LowQueue >= c.HighQueue {
		return fmt.Errorf("queue thresholds must satisfy 0 <= low < high")
	}
	if c.ScaleOutWindows < 1 || c.ScaleInWindows < 1 {
		return fmt.Errorf("scaling window counts must be positive")
	}
	if c.Cooldown < 0 {
		return fmt.Errorf("cooldown cannot be negative")
	}
	if math.IsNaN(c.ContinuityMinRatio) || math.IsInf(c.ContinuityMinRatio, 0) ||
		math.IsNaN(c.ContinuityMaxRatio) || math.IsInf(c.ContinuityMaxRatio, 0) ||
		c.ContinuityMinRatio <= 0 || c.ContinuityMinRatio > c.ContinuityMaxRatio {
		return fmt.Errorf("continuity ratios must satisfy 0 < min <= max")
	}
	if math.IsNaN(c.FreshnessWindowCount) || math.IsInf(c.FreshnessWindowCount, 0) ||
		c.FreshnessWindowCount <= 0 || c.MinSampleCount <= 0 {
		return fmt.Errorf("freshness windows and minimum sample count must be positive")
	}
	return nil
}
