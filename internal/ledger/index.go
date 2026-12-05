package ledger

import (
	"slices"
	"strconv"
	"strings"

	"choircarry/internal/model"
)

type Summary struct {
	ID        string      `json:"id"`
	Revisions int         `json:"revisions"`
	Score     model.Score `json:"score"`
	Excluded  []string    `json:"excluded"`
}

func ordinal(id string) int {
	number, _ := strconv.Atoi(strings.TrimPrefix(id, "plan-"))
	return number
}

func (l *Ledger) List() []Summary {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make([]Summary, 0, len(l.data.Plans))
	for _, entry := range l.data.Plans {
		plan, excluded := entry.Current()
		result = append(result, Summary{ID: entry.ID, Revisions: len(entry.Withdrawals), Score: plan.Score,
			Excluded: append([]string{}, excluded...)})
	}
	slices.SortFunc(result, func(a, b Summary) int {
		return ordinal(b.ID) - ordinal(a.ID)
	})
	return result
}

func (e Entry) At(revision int) (model.Plan, []string, error) {
	if revision < 0 || revision > len(e.Withdrawals) {
		return model.Plan{}, nil, ErrMissing
	}
	if revision == 0 {
		return e.Issued, nil, nil
	}
	item := e.Withdrawals[revision-1]
	return item.Plan, item.Excluded, nil
}
