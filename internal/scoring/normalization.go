package scoring

import "math"

func clamp(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}

func round6(value float64) float64 {
	return math.Round(value*1_000_000) / 1_000_000
}

type weightedValue struct {
	value  *float64
	weight float64
}

func normalizedWeightedMean(values ...weightedValue) *float64 {
	weightedSum, availableWeight := 0.0, 0.0
	for _, item := range values {
		if item.value == nil {
			continue
		}
		weightedSum += item.weight * *item.value
		availableWeight += item.weight
	}
	if availableWeight == 0 {
		return nil
	}
	result := weightedSum / availableWeight
	return &result
}

func oneMinus(value *float64) *float64 {
	if value == nil {
		return nil
	}
	result := 1 - clamp(*value)
	return &result
}
