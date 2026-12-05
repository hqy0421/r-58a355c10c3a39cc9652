// Command loandesk recommends temporary singer loans from a neighbouring
// choir for the empty chairs left after home-choir withdrawals. It is a
// read-only advisory tool: it never opens or writes the published-plan ledger,
// so the issued edition remains exactly what the stage desk is using.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"choircarry/internal/loan"
	"choircarry/internal/model"
	"choircarry/internal/planner"
)

func main() {
	programFile := flag.String("program", "examples/evening.json", "home program JSON path")
	neighborFile := flag.String("neighbors", "examples/northside-neighbors.json", "neighbour choir roster JSON path")
	withdraw := flag.String("withdrawn", "", "comma-separated home singer IDs who are absent")
	songsFlag := flag.String("songs", "", "comma-separated adjacent song IDs to staff (defaults to the first two songs)")
	outJSON := flag.String("out", "", "optional path to write the JSON recommendation (stdout still gets the text summary)")
	flag.Parse()

	program, err := loadProgram(*programFile)
	if err != nil {
		fatal(err)
	}
	roster, err := loan.ReadRoster(*neighborFile)
	if err != nil {
		fatal(err)
	}
	withdrawn := splitCSV(*withdraw)
	for _, id := range withdrawn {
		if _, ok := program.Singer(id); !ok {
			fatal(fmt.Errorf("withdrawn singer %q is not in the program", id))
		}
	}

	songIDs := splitCSV(*songsFlag)
	if len(songIDs) == 0 {
		if len(program.Songs) < 2 {
			fatal(errors.New("program has fewer than two songs; pass -songs explicitly"))
		}
		songIDs = []string{program.Songs[0].ID, program.Songs[1].ID}
	}

	// Derive the empty chairs with the same exact planner the service uses,
	// but keep the result in memory only.
	plan, err := planner.Solve(context.Background(), program, planner.Options{Excluded: withdrawn})
	if err != nil {
		fatal(fmt.Errorf("derive withdrawal plan: %w", err))
	}
	report, err := loan.Plan(context.Background(), program, *roster, withdrawn, songIDs, plan.Gaps)
	if err != nil {
		fatal(err)
	}

	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fatal(err)
	}
	if *outJSON != "" {
		if err := os.WriteFile(*outJSON, append(raw, '\n'), 0o600); err != nil {
			fatal(err)
		}
	}
	fmt.Println(textSummary(program, report))
	fmt.Println("---- machine-readable JSON ----")
	fmt.Println(string(raw))
}

func loadProgram(path string) (model.Program, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return model.Program{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var program model.Program
	if err := decoder.Decode(&program); err != nil {
		return model.Program{}, fmt.Errorf("load program: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return model.Program{}, errors.New("program file must contain exactly one JSON object")
	}
	if err := program.Validate(); err != nil {
		return model.Program{}, err
	}
	return program, nil
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

func textSummary(program model.Program, r loan.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Loan recommendation for %q\n", r.ProgramTitle)
	fmt.Fprintf(&b, "Neighbour roster: %s\n", r.NeighbourTitle)
	if len(r.Withdrawn) > 0 {
		fmt.Fprintf(&b, "Home singers absent: %s\n", strings.Join(r.Withdrawn, ", "))
	}
	fmt.Fprintf(&b, "Songs staffed: %s\n", strings.Join(r.SongIDs, " -> "))
	fmt.Fprintf(&b, "Empty chairs: %d, filled by loan: %d, borrowed singers needed: %d\n",
		r.EmptySeats, r.FilledSeats, r.BorrowedCount)
	if !r.Exact {
		b.WriteString("Note: the search budget was reached; the figures are the best arrangement found, not a proven minimum.\n")
	}
	if r.AllFilled {
		b.WriteString("Result: every empty chair is covered.\n")
	} else {
		b.WriteString("Result: NOT fully staffed. Remaining empty chairs:\n")
		for _, seat := range r.RemainingGaps {
			fmt.Fprintf(&b, "  - %s / chair %s\n", seat.SongID, seat.ChairID)
		}
	}
	b.WriteString("\nPer-chair candidate types:\n")
	for _, chair := range r.Chairs {
		status := "EMPTY"
		if chair.Filled {
			status = "filled by " + chair.AssignedTo + " (" + chair.AssignedFit + ")"
		}
		fmt.Fprintf(&b, "  %s / %-7s voice=%s range=[%d..%d] home-fit=%d cover-fit=%d out-of-range=%d unapproved=%d -> %s\n",
			chair.SongID, chair.ChairID, chair.Voice, chair.Required.Low, chair.Required.High,
			chair.HomeCount, chair.CoverCount, chair.OutOfRange, chair.Unapproved, status)
		if !chair.Filled && chair.Reason != "" {
			fmt.Fprintf(&b, "      still empty: %s\n", chair.Reason)
		}
	}
	b.WriteString("\nEach borrowed singer's route:\n")
	for _, assignment := range r.Assignments {
		route := make([]string, 0, len(assignment.Seats))
		for _, seat := range assignment.Seats {
			route = append(route, fmt.Sprintf("%s/%s(%s,%s)", seat.SongID, seat.ChairID, seat.Voice, seat.Fit))
		}
		fmt.Fprintf(&b, "  %-6s %s (home %s): %s\n", assignment.SingerID, assignment.Name, assignment.Home, strings.Join(route, " + "))
		if assignment.VoiceMove != nil {
			move := assignment.VoiceMove
			fmt.Fprintf(&b, "      voice change %s->%s needs %ds, window %ds (OK: %v)\n",
				move.FromVoice, move.ToVoice, move.Required, move.Window, move.Required <= move.Window)
		}
	}
	b.WriteString("\nPublished ledger untouched: this is advisory only.")
	return b.String()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "loandesk:", err)
	os.Exit(1)
}
