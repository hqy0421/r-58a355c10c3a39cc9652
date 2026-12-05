package recovery

import "choircarry/internal/model"

type SongDiff struct {
	SongID       string   `json:"song_id"`
	Title        string   `json:"title"`
	Changes      []Change `json:"changes"`
	Covered      int      `json:"covered"`
	NewlyCovered int      `json:"newly_covered"`
	NewlyEmpty   int      `json:"newly_empty"`
	Recast       int      `json:"recast"`
}

type Comparison struct {
	Before model.Score `json:"before"`
	After  model.Score `json:"after"`
	Songs  []SongDiff  `json:"songs"`
}

func Summarize(p model.Program, before, after model.Plan) Comparison {
	result := Comparison{Before: before.Score, After: after.Score, Songs: make([]SongDiff, 0, len(p.Songs))}
	for _, song := range p.Songs {
		prior, _ := before.Lineup(song.ID)
		later, _ := after.Lineup(song.ID)
		item := SongDiff{SongID: song.ID, Title: song.Title, Changes: make([]Change, 0)}
		for _, chair := range song.Chairs {
			first, _ := prior.Placement(chair.ID)
			second, _ := later.Placement(chair.ID)
			if second.SingerID != "" {
				item.Covered++
			}
			if first.SingerID == second.SingerID {
				continue
			}
			item.Changes = append(item.Changes, Change{Seat: model.Seat{SongID: song.ID, ChairID: chair.ID},
				Voice: chair.Voice, From: first.SingerID, To: second.SingerID})
			switch {
			case first.SingerID == "":
				item.NewlyCovered++
			case second.SingerID == "":
				item.NewlyEmpty++
			default:
				item.Recast++
			}
		}
		result.Songs = append(result.Songs, item)
	}
	return result
}
