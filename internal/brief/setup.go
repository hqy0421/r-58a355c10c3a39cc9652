package brief

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"choircarry/internal/model"
)

const maxSetupBytes = 32 << 10

var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

type Track struct {
	SongID      string `json:"song_id"`
	Duration    int    `json:"duration_seconds"`
	Accompanist string `json:"accompanist,omitempty"`
	Cue         string `json:"cue,omitempty"`
}

type Setup struct {
	Venue     string  `json:"venue"`
	EventDay  string  `json:"event_day"`
	Start     string  `json:"start"`
	StageLead string  `json:"stage_lead"`
	Tracks    []Track `json:"tracks"`
}

func label(value, name string, limit int, required bool) error {
	if (required && strings.TrimSpace(value) == "") || !utf8.ValidString(value) ||
		utf8.RuneCountInString(value) > limit || strings.ContainsFunc(value, unicode.IsControl) {
		return fmt.Errorf("%s must be a single line of up to %d characters", name, limit)
	}
	return nil
}

func (s Setup) Validate(program model.Program) error {
	if err := label(s.Venue, "venue", 110, true); err != nil {
		return err
	}
	if err := label(s.EventDay, "day", 60, true); err != nil {
		return err
	}
	if err := label(s.StageLead, "stage lead", 80, true); err != nil {
		return err
	}
	if !clock.MatchString(s.Start) {
		return errors.New("curtain time must use a 24-hour HH:MM clock")
	}
	if len(s.Tracks) != len(program.Songs) {
		return errors.New("supply one timing for every song in the program")
	}
	seen := make(map[string]bool)
	for _, track := range s.Tracks {
		if _, known := program.Song(track.SongID); !known || seen[track.SongID] {
			return fmt.Errorf("timing has an unknown or repeated song %q", track.SongID)
		}
		seen[track.SongID] = true
		if track.Duration <= 0 || track.Duration > 7200 {
			return fmt.Errorf("song %q needs a duration between 1 and 7200 seconds", track.SongID)
		}
		if err := label(track.Accompanist, "accompanist", 100, false); err != nil {
			return err
		}
		if err := label(track.Cue, "start cue", 180, false); err != nil {
			return err
		}
	}
	return nil
}

func ReadSetup(path string, program model.Program) (*Setup, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxSetupBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxSetupBytes {
		return nil, errors.New("stage timings file is too large")
	}
	if len(raw) == 0 {
		return nil, fs.ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var data Setup
	if err := decoder.Decode(&data); err != nil {
		return nil, fmt.Errorf("read stage timings: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, errors.New("stage timings file must contain a single object")
	}
	if err := data.Validate(program); err != nil {
		return nil, err
	}
	return &data, nil
}

func startSeconds(text string) int {
	parts := clock.FindStringSubmatch(text)
	hour, _ := strconv.Atoi(parts[1])
	minute, _ := strconv.Atoi(parts[2])
	return hour*3600 + minute*60
}

func clockText(seconds int) string {
	const dayLength = 24 * 3600
	spill, within := seconds/dayLength, seconds%dayLength
	text := fmt.Sprintf("%02d:%02d:%02d", within/3600, within/60%60, within%60)
	if spill > 0 {
		text += fmt.Sprintf(" (+%d day)", spill)
	}
	return text
}
