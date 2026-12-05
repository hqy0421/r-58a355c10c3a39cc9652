package httpapi

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"

	"choircarry/internal/brief"
	"choircarry/internal/eligibility"
	"choircarry/internal/ledger"
	"choircarry/internal/model"
	"choircarry/internal/recovery"
)

func requestedRevision(request *http.Request, key string, fallback int) (int, error) {
	values, supplied := request.URL.Query()[key]
	if !supplied {
		return fallback, nil
	}
	if len(values) != 1 {
		return 0, errors.New("supply exactly one " + key)
	}
	number, err := strconv.Atoi(values[0])
	if err != nil || number < 0 {
		return 0, errors.New(key + " must be a non-negative integer")
	}
	return number, nil
}

func (s service) loadVersion(w http.ResponseWriter, r *http.Request) (ledger.Entry, int, bool) {
	entry, err := s.ledger.Get(r.PathValue("id"))
	if err != nil {
		storageError(w, err)
		return ledger.Entry{}, 0, false
	}
	revision, err := requestedRevision(r, "revision", len(entry.Withdrawals))
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return ledger.Entry{}, 0, false
	}
	if revision > len(entry.Withdrawals) {
		fail(w, http.StatusNotFound, errors.New("published revision not found"))
		return ledger.Entry{}, 0, false
	}
	return entry, revision, true
}

func (s service) listPlans(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.ledger.List())
}

func (s service) readRunbook(w http.ResponseWriter, r *http.Request) (brief.Runbook, bool) {
	entry, revision, ok := s.loadVersion(w, r)
	if !ok {
		return brief.Runbook{}, false
	}
	plan, _, err := entry.At(revision)
	if err != nil {
		storageError(w, err)
		return brief.Runbook{}, false
	}
	book, err := brief.Build(s.program, plan, entry.ID, revision, s.setup)
	if err != nil {
		storageError(w, err)
		return brief.Runbook{}, false
	}
	return book, true
}

func (s service) runbook(w http.ResponseWriter, r *http.Request) {
	if book, ok := s.readRunbook(w, r); ok {
		writeJSON(w, http.StatusOK, book)
	}
}

func (s service) castingCSV(w http.ResponseWriter, r *http.Request) {
	book, ok := s.readRunbook(w, r)
	if !ok {
		return
	}
	key := r.URL.Query().Get("song")
	if key != "" {
		if _, exists := book.Song(key); !exists {
			fail(w, http.StatusNotFound, errors.New("song is absent from this program"))
			return
		}
	}
	exportCSV(w, book.PlanID+"-casting.csv", func(out *bytes.Buffer) error {
		return brief.WriteCasting(out, book, key)
	})
}

func (s service) cueCSV(w http.ResponseWriter, r *http.Request) {
	if book, ok := s.readRunbook(w, r); ok {
		exportCSV(w, book.PlanID+"-cues.csv", func(out *bytes.Buffer) error {
			return brief.WriteCueRows(out, book)
		})
	}
}

func exportCSV(w http.ResponseWriter, name string, write func(*bytes.Buffer) error) {
	var content bytes.Buffer
	content.WriteString("\uFEFF")
	if err := write(&content); err != nil {
		storageError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(name))
	w.Write(content.Bytes())
}

func (s service) assessChair(w http.ResponseWriter, r *http.Request) {
	seat := model.Seat{SongID: r.PathValue("song"), ChairID: r.PathValue("chair")}
	if !s.program.HasSeat(seat) {
		fail(w, http.StatusNotFound, errors.New("chair is absent from this song"))
		return
	}
	var plan *model.Plan
	var absent []string
	if r.PathValue("id") != "" {
		entry, revision, ok := s.loadVersion(w, r)
		if !ok {
			return
		}
		var current model.Plan
		var err error
		current, absent, err = entry.At(revision)
		if err != nil {
			storageError(w, err)
			return
		}
		plan = &current
	}
	report, err := eligibility.Assess(s.program, seat, plan, absent)
	if err != nil {
		storageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s service) compare(w http.ResponseWriter, r *http.Request) {
	entry, upper, ok := s.loadVersion(w, r)
	if !ok {
		return
	}
	lower, err := requestedRevision(r, "against", 0)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	earlier, _, err := entry.At(lower)
	if err != nil {
		storageError(w, err)
		return
	}
	later, _, err := entry.At(upper)
	if err != nil {
		storageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Revision   int                 `json:"revision"`
		Against    int                 `json:"against"`
		Comparison recovery.Comparison `json:"comparison"`
	}{upper, lower, recovery.Summarize(s.program, earlier, later)})
}
