package main

import (
	"encoding/csv"
	"io"
	"sort"
	"strconv"
	"sync"
	"time"
)

// maxHistory is how many results are kept in memory for the CSV export.
const maxHistory = 5000

// Result is the outcome of one check.
type Result struct {
	Target     string    `json:"target"`
	URL        string    `json:"url"`
	Up         bool      `json:"up"`
	StatusCode int       `json:"status_code"`
	Title      string    `json:"title,omitempty"`
	LatencyMS  int64     `json:"latency_ms"`
	Error      string    `json:"error,omitempty"`
	CheckedAt  time.Time `json:"checked_at"`
}

// Store keeps the targets and their check results in memory.
type Store struct {
	mu      sync.RWMutex
	targets map[string]Target
	latest  map[string]Result
	history []Result
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{
		targets: map[string]Target{},
		latest:  map[string]Result{},
	}
}

// AddTarget adds t and reports whether its name was new.
func (s *Store) AddTarget(t Target) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.targets[t.Name]; ok {
		return false
	}
	s.targets[t.Name] = t
	return true
}

// Targets returns the targets sorted by name.
func (s *Store) Targets() []Target {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Target, 0, len(s.targets))
	for _, t := range s.targets {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Record saves the result of a check.
func (s *Store) Record(r Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latest[r.Target] = r
	s.history = append(s.history, r)
	if len(s.history) > maxHistory {
		s.history = s.history[len(s.history)-maxHistory:]
	}
}

// Latest returns the most recent result for the named target.
func (s *Store) Latest(name string) (Result, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.latest[name]
	return r, ok
}

// WriteCSV writes every kept result, oldest first.
func (s *Store) WriteCSV(w io.Writer) error {
	s.mu.RLock()
	history := append([]Result(nil), s.history...)
	s.mu.RUnlock()

	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"checked_at", "target", "url", "up", "status_code", "latency_ms", "title", "error"}); err != nil {
		return err
	}
	for _, r := range history {
		row := []string{
			r.CheckedAt.Format(time.RFC3339),
			r.Target,
			r.URL,
			strconv.FormatBool(r.Up),
			strconv.Itoa(r.StatusCode),
			strconv.FormatInt(r.LatencyMS, 10),
			r.Title,
			r.Error,
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
