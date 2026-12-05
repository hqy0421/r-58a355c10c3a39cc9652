package model

import (
	"fmt"
	"regexp"
	"strings"
)

var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)

func (p Program) Validate() error {
	if strings.TrimSpace(p.Title) == "" || len(p.Songs) == 0 {
		return fmt.Errorf("program needs a title and at least one song")
	}
	if len(p.Songs) > 24 || len(p.Singers) > 32 {
		return fmt.Errorf("program allows at most 24 songs and 32 singers")
	}

	singerIDs := make(map[string]bool)
	for _, singer := range p.Singers {
		if !identifier.MatchString(singer.ID) || singerIDs[singer.ID] || strings.TrimSpace(singer.Name) == "" {
			return fmt.Errorf("invalid or repeated singer %q", singer.ID)
		}
		singerIDs[singer.ID] = true
		if err := validateSinger(singer); err != nil {
			return err
		}
	}

	songIDs := make(map[string]bool)
	for i, song := range p.Songs {
		if !identifier.MatchString(song.ID) || songIDs[song.ID] || strings.TrimSpace(song.Title) == "" {
			return fmt.Errorf("invalid or repeated song %q", song.ID)
		}
		songIDs[song.ID] = true
		if song.GapBefore < 0 || song.GapBefore > 3600 || (i == 0 && song.GapBefore != 0) {
			return fmt.Errorf("invalid interval before song %q", song.ID)
		}
		if len(song.Chairs) == 0 || len(song.Chairs) > 8 {
			return fmt.Errorf("song %q needs one to eight chairs", song.ID)
		}
		chairIDs := make(map[string]bool)
		for _, chair := range song.Chairs {
			if !identifier.MatchString(chair.ID) || chairIDs[chair.ID] ||
				!identifier.MatchString(chair.Voice) || !chair.Range.Valid() {
				return fmt.Errorf("invalid or repeated chair %q in song %q", chair.ID, song.ID)
			}
			chairIDs[chair.ID] = true
		}
	}
	return nil
}

func validateSinger(singer Singer) error {
	if !identifier.MatchString(singer.Home) || !singer.Range.Valid() ||
		singer.SwitchSeconds < 0 || singer.SwitchSeconds > 3600 {
		return fmt.Errorf("invalid voice, range or movement time for singer %q", singer.ID)
	}
	voices := map[string]bool{singer.Home: true}
	for _, voice := range singer.Covers {
		if !identifier.MatchString(voice) || voices[voice] {
			return fmt.Errorf("invalid or repeated cover %q for singer %q", voice, singer.ID)
		}
		voices[voice] = true
	}
	seen := make(map[[2]string]bool)
	for _, move := range singer.Moves {
		key := [2]string{move.From, move.To}
		if !voices[move.From] || !voices[move.To] || move.From == move.To ||
			seen[key] || move.Seconds < 0 || move.Seconds > 3600 {
			return fmt.Errorf("invalid or repeated move %q to %q for singer %q", move.From, move.To, singer.ID)
		}
		seen[key] = true
	}
	return nil
}
