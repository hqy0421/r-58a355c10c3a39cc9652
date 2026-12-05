package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"

	"choircarry/internal/brief"
	"choircarry/internal/carry"
	"choircarry/internal/ledger"
	"choircarry/internal/model"
	"choircarry/internal/planner"
	"choircarry/internal/recovery"
)

type service struct {
	program  model.Program
	ledger   *ledger.Ledger
	setup    *brief.Setup
	notebook *brief.Notebook
}

func New(program model.Program, store *ledger.Ledger) http.Handler {
	return Desk(program, store, nil, nil)
}

func Desk(program model.Program, store *ledger.Ledger, setup *brief.Setup, notebook *brief.Notebook) http.Handler {
	s := service{program: program, ledger: store, setup: setup, notebook: notebook}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", studioHome)
	mux.HandleFunc("GET /studio/{$}", studioResource)
	mux.HandleFunc("GET /studio/{asset}", studioResource)
	mux.HandleFunc("GET /program", s.getProgram)
	mux.HandleFunc("GET /program/songs/{song}/chairs/{chair}", s.assessChair)
	mux.HandleFunc("GET /plans", s.listPlans)
	mux.HandleFunc("POST /plans/preview", s.preview)
	mux.HandleFunc("POST /plans", s.issue)
	mux.HandleFunc("GET /plans/{id}", s.getPlan)
	mux.HandleFunc("POST /plans/{id}/withdrawals", s.withdraw)
	mux.HandleFunc("GET /plans/{id}/calls/{singer}", s.calls)
	mux.HandleFunc("GET /plans/{id}/runbook", s.runbook)
	mux.HandleFunc("GET /plans/{id}/casting.csv", s.castingCSV)
	mux.HandleFunc("GET /plans/{id}/cues.csv", s.cueCSV)
	mux.HandleFunc("GET /plans/{id}/songs/{song}/chairs/{chair}", s.assessChair)
	mux.HandleFunc("GET /plans/{id}/compare", s.compare)
	if s.notebook != nil {
		s.notesRoutes(mux)
	}
	return mux
}

type planRequest struct {
	Pins []model.Pin `json:"pins"`
}

type withdrawalRequest struct {
	SingerID string `json:"singer_id"`
}

type callsResponse struct {
	PlanID   string       `json:"plan_id"`
	Revision int          `json:"revision"`
	SingerID string       `json:"singer_id"`
	Calls    []carry.Call `json:"calls"`
}

func (s service) getProgram(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.program)
}

func (s service) preview(w http.ResponseWriter, r *http.Request) {
	var input planRequest
	if err := readJSON(w, r, &input); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	preview, err := planner.Solve(r.Context(), s.program, planner.Options{Pins: input.Pins})
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s service) issue(w http.ResponseWriter, r *http.Request) {
	var input planRequest
	if err := readJSON(w, r, &input); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	plan, err := planner.Solve(r.Context(), s.program, planner.Options{Pins: input.Pins})
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err)
		return
	}
	entry, err := s.ledger.Issue(input.Pins, plan)
	if err != nil {
		storageError(w, err)
		return
	}
	w.Header().Set("Location", "/plans/"+entry.ID)
	writeJSON(w, http.StatusCreated, entry)
}

func (s service) getPlan(w http.ResponseWriter, r *http.Request) {
	entry, err := s.ledger.Get(r.PathValue("id"))
	if err != nil {
		storageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s service) withdraw(w http.ResponseWriter, r *http.Request) {
	var input withdrawalRequest
	if err := readJSON(w, r, &input); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	entry, err := s.ledger.Get(r.PathValue("id"))
	if err != nil {
		storageError(w, err)
		return
	}
	current, absent := entry.Current()
	report, err := recovery.Withdraw(r.Context(), s.program, current, entry.Pins, absent, input.SingerID)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err)
		return
	}
	updated, err := s.ledger.Append(entry.ID, len(entry.Withdrawals), report)
	if err != nil {
		storageError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, updated)
}

func (s service) calls(w http.ResponseWriter, r *http.Request) {
	entry, err := s.ledger.Get(r.PathValue("id"))
	if err != nil {
		storageError(w, err)
		return
	}
	singer, ok := s.program.Singer(r.PathValue("singer"))
	if !ok {
		fail(w, http.StatusNotFound, errors.New("singer not found"))
		return
	}
	plan, _ := entry.Current()
	writeJSON(w, http.StatusOK, callsResponse{
		PlanID: entry.ID, Revision: len(entry.Withdrawals), SingerID: singer.ID, Calls: carry.Calls(s.program, plan, singer),
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, output any) error {
	body := http.MaxBytesReader(w, r.Body, 64<<10)
	defer body.Close()
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return fmt.Errorf("invalid JSON request: %w", err)
	}
	if len(raw) == 0 || raw[0] != '{' {
		return errors.New("request must be a JSON object")
	}
	if err := decoder.Decode(output); err != io.EOF {
		return errors.New("request must contain exactly one JSON object")
	}
	object := json.NewDecoder(bytes.NewReader(raw))
	object.DisallowUnknownFields()
	if err := object.Decode(output); err != nil {
		return fmt.Errorf("invalid JSON request: %w", err)
	}
	return nil
}

func storageError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ledger.ErrMissing):
		fail(w, http.StatusNotFound, err)
	case errors.Is(err, ledger.ErrConflict):
		fail(w, http.StatusConflict, err)
	default:
		log.Printf("published plan store: %v", err)
		fail(w, http.StatusInternalServerError, errors.New("could not save or load published plan"))
	}
}

func fail(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}
