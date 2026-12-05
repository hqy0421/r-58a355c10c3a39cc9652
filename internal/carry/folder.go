package carry

import "choircarry/internal/model"

type ActionRow struct {
	SingerID string `json:"singer_id"`
	Name     string `json:"name"`
	Call
}

type SongCalls struct {
	SongID   string      `json:"song_id"`
	Title    string      `json:"title"`
	Window   int         `json:"window_seconds"`
	Onstage  int         `json:"onstage"`
	Switches int         `json:"switches"`
	Rows     []ActionRow `json:"rows"`
}

func BySong(p model.Program, plan model.Plan) []SongCalls {
	result := make([]SongCalls, len(plan.Lineups))
	for i, song := range plan.Lineups {
		modelSong := p.Songs[i]
		result[i] = SongCalls{SongID: song.SongID, Title: modelSong.Title, Window: modelSong.GapBefore,
			Rows: make([]ActionRow, 0)}
	}
	for _, singer := range p.Singers {
		for i, call := range Calls(p, plan, singer) {
			target := &result[i]
			if call.Action == "off" {
				continue
			}
			if call.Action != "exit" {
				target.Onstage++
			}
			if call.Action == "switch" {
				target.Switches++
			}
			target.Rows = append(target.Rows, ActionRow{SingerID: singer.ID, Name: singer.Name, Call: call})
		}
	}
	return result
}
