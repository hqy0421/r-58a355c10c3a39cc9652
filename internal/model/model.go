package model

type Range struct {
	Low  int `json:"low"`
	High int `json:"high"`
}

func (r Range) Valid() bool {
	return 0 <= r.Low && r.Low <= r.High && r.High <= 127
}

func (r Range) Contains(other Range) bool {
	return r.Low <= other.Low && r.High >= other.High
}

type MoveRule struct {
	From    string `json:"from"`
	To      string `json:"to"`
	Seconds int    `json:"seconds"`
}

type Singer struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Home          string     `json:"home"`
	Covers        []string   `json:"covers"`
	Range         Range      `json:"range"`
	SwitchSeconds int        `json:"switch_seconds"`
	Moves         []MoveRule `json:"moves,omitempty"`
}

type Chair struct {
	ID    string `json:"id"`
	Voice string `json:"voice"`
	Range Range  `json:"range"`
}

type Song struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	GapBefore int     `json:"gap_before_seconds"`
	Chairs    []Chair `json:"chairs"`
}

type Program struct {
	Title   string   `json:"title"`
	Singers []Singer `json:"singers"`
	Songs   []Song   `json:"songs"`
}

type Seat struct {
	SongID  string `json:"song_id"`
	ChairID string `json:"chair_id"`
}

type Pin struct {
	Seat
	SingerID string `json:"singer_id"`
}

type Placement struct {
	ChairID  string `json:"chair_id"`
	Voice    string `json:"voice"`
	SingerID string `json:"singer_id"`
}

type Lineup struct {
	SongID     string      `json:"song_id"`
	Placements []Placement `json:"placements"`
}

type Score struct {
	Gaps          int `json:"gaps"`
	ChangedSeats  int `json:"changed_seats"`
	VoiceSwitches int `json:"voice_switches"`
	Covers        int `json:"covers"`
}

type Gap struct {
	Seat
	Voice    string `json:"voice"`
	Reason   string `json:"reason"`
	Eligible int    `json:"eligible"`
}

type Transition struct {
	SingerID  string `json:"singer_id"`
	FromSong  string `json:"from_song"`
	ToSong    string `json:"to_song"`
	FromVoice string `json:"from_voice"`
	ToVoice   string `json:"to_voice"`
	Required  int    `json:"required_seconds"`
	Available int    `json:"available_seconds"`
}

type Plan struct {
	Lineups     []Lineup     `json:"lineups"`
	Score       Score        `json:"score"`
	Gaps        []Gap        `json:"gaps"`
	Transitions []Transition `json:"transitions"`
}

func (p Program) Singer(id string) (Singer, bool) {
	for _, singer := range p.Singers {
		if singer.ID == id {
			return singer, true
		}
	}
	return Singer{}, false
}

func (p Program) HasSeat(seat Seat) bool {
	_, found := p.Chair(seat)
	return found
}

func (l Lineup) BySinger() map[string]Placement {
	result := make(map[string]Placement)
	for _, place := range l.Placements {
		if place.SingerID != "" {
			result[place.SingerID] = place
		}
	}
	return result
}
