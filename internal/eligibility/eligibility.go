package eligibility

import (
	"slices"

	"choircarry/internal/model"
)

const (
	Home       = "home"
	Cover      = "cover"
	OutOfRange = "out_of_range"
	Unapproved = "unapproved_voice"
)

func Classify(singer model.Singer, chair model.Chair) string {
	if !singer.Range.Contains(chair.Range) {
		return OutOfRange
	}
	if singer.Home == chair.Voice {
		return Home
	}
	if slices.Contains(singer.Covers, chair.Voice) {
		return Cover
	}
	return Unapproved
}

func ForChair(singers []model.Singer, chair model.Chair) []model.Singer {
	result := make([]model.Singer, 0)
	for _, singer := range singers {
		kind := Classify(singer, chair)
		if kind == Home || kind == Cover {
			result = append(result, singer)
		}
	}
	return result
}
