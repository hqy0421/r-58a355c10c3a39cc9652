package brief

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func literal(value string) string {
	if first := strings.TrimLeft(value, " \t\r\n"); first != "" && strings.ContainsRune("=+-@", rune(first[0])) {
		return "'" + value
	}
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") {
		return "'" + value
	}
	return value
}

func writeRecords(out io.Writer, records [][]string) error {
	writer := csv.NewWriter(out)
	writer.UseCRLF = true
	for _, row := range records {
		clean := make([]string, len(row))
		for i, cell := range row {
			clean[i] = literal(cell)
		}
		if err := writer.Write(clean); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func WriteCasting(out io.Writer, run Runbook, songID string) error {
	rows := [][]string{{"Plan", "Revision", "Song", "Order", "Start", "End", "Chair",
		"Voice", "Singer ID", "Singer", "MIDI low", "MIDI high", "Gap reason"}}
	found := false
	for _, song := range run.Songs {
		if songID != "" && songID != song.ID {
			continue
		}
		found = true
		for _, seat := range song.Seats {
			rows = append(rows, []string{
				run.PlanID, strconv.Itoa(run.Revision), song.Title, strconv.Itoa(song.Number), song.Start,
				song.End, seat.ChairID, seat.Voice, seat.SingerID, seat.Name,
				strconv.Itoa(seat.Range.Low), strconv.Itoa(seat.Range.High), seat.Gap,
			})
		}
	}
	if !found {
		return fmt.Errorf("song %q has no casting in this program", songID)
	}
	return writeRecords(out, rows)
}

func WriteCueRows(out io.Writer, run Runbook) error {
	rows := [][]string{{"Plan", "Revision", "Order", "Song", "Start", "End",
		"Change window (seconds)", "Accompanist", "Cue", "Open chairs"}}
	for _, song := range run.Songs {
		var empty []string
		for _, chair := range song.Seats {
			if chair.SingerID == "" {
				empty = append(empty, chair.ChairID)
			}
		}
		rows = append(rows, []string{run.PlanID, strconv.Itoa(run.Revision), strconv.Itoa(song.Number), song.Title,
			song.Start, song.End, strconv.Itoa(song.GapBefore), song.Accompanist, song.Cue, strings.Join(empty, "; ")})
	}
	return writeRecords(out, rows)
}
