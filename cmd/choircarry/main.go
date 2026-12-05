package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"choircarry/internal/brief"
	"choircarry/internal/httpapi"
	"choircarry/internal/ledger"
	"choircarry/internal/model"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	programFile := flag.String("program", "examples/evening.json", "program JSON path")
	ledgerFile := flag.String("ledger", "var/plans.json", "published plans JSON path")
	setupFile := flag.String("stage", "", "optional stage timings JSON path")
	flag.Parse()

	program, fingerprint, err := loadProgram(*programFile)
	if err != nil {
		log.Fatal(err)
	}
	store, err := ledger.Open(*ledgerFile, fingerprint)
	if err != nil {
		log.Fatal(err)
	}
	setup, err := brief.ReadSetup(*setupFile, program)
	if err != nil {
		log.Fatal(err)
	}
	notebook, err := brief.OpenNotes(*ledgerFile + ".stage-notes.json")
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr: *addr, Handler: httpapi.Desk(program, store, setup, notebook),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second,
	}
	log.Printf("ChoirCarry serving %q on %s", program.Title, *addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func loadProgram(path string) (model.Program, string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return model.Program{}, "", err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var program model.Program
	if err := d.Decode(&program); err != nil {
		return model.Program{}, "", fmt.Errorf("load program: %w", err)
	}
	if err := d.Decode(new(json.RawMessage)); err != io.EOF {
		return model.Program{}, "", errors.New("program file must contain exactly one JSON object")
	}
	if err := program.Validate(); err != nil {
		return model.Program{}, "", err
	}
	canonical, err := json.Marshal(program)
	if err != nil {
		return model.Program{}, "", err
	}
	return program, fmt.Sprintf("%x", sha256.Sum256(canonical)), nil
}
