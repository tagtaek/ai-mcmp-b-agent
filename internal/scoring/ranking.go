package scoring

import (
	"sort"

	"ai-mcmp-b-agent/internal/domain"
)

func Rank(items []domain.RankingItem) {
	// Sorting uses unrounded scores so display rounding cannot create or break a
	// tie. Resource ID is the explicit deterministic tie-breaker.
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].RawFinalScore == items[j].RawFinalScore {
			return items[i].ResourceID < items[j].ResourceID
		}
		return items[i].RawFinalScore > items[j].RawFinalScore
	})
	for index := range items {
		items[index].Rank = index + 1
	}
}
