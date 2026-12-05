// Package history keeps each farmer's past checks on the server, keyed by an
// anonymous random ID. Entries hold no personal data: only what was checked,
// the verdict and the money involved.
package history

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

// Limits keep memory and disk bounded even under abuse.
const (
	MaxPerFarmer = 50
	maxFarmers   = 10000
)

// Entry is one past check.
type Entry struct {
	FarmerID string    `json:"farmer"`
	At       time.Time `json:"at"`
	Module   string    `json:"module"`
	Level    string    `json:"level"`
	Headline string    `json:"headline"`
	Saved    float64   `json:"saved"` // ₹ the farmer avoided losing by following the advice
}

// Store is where history lives. Production could swap in a database.
type Store interface {
	Add(e Entry) error
	List(farmerID string) []Entry // newest first
}

// FileStore keeps entries in memory and appends them to a JSON-lines file so they survive restarts.
type FileStore struct {
	mu      sync.Mutex
	path    string // empty: memory only
	entries map[string][]Entry
}

// Open loads an existing history file, or starts empty when path is "" or the file does not exist.
func Open(path string) (*FileStore, error) {
	s := &FileStore{path: path, entries: map[string][]Entry{}}
	if path == "" {
		return s, nil
	}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open history: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.FarmerID != "" {
			s.insert(e)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read history: %w", err)
	}
	return s, nil
}

func (s *FileStore) insert(e Entry) {
	if _, ok := s.entries[e.FarmerID]; !ok && len(s.entries) >= maxFarmers {
		return // refuse new farmers rather than grow without bound
	}
	list := append(s.entries[e.FarmerID], e)
	if len(list) > MaxPerFarmer {
		list = list[len(list)-MaxPerFarmer:]
	}
	s.entries[e.FarmerID] = list
}

// Add records an entry and appends it to the file.
func (s *FileStore) Add(e Entry) error {
	if e.FarmerID == "" {
		return fmt.Errorf("add history: missing farmer id")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insert(e)
	if s.path == "" {
		return nil
	}
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("append history: %w", err)
	}
	defer f.Close()
	b, _ := json.Marshal(e) // Entry has only plain fields, so Marshal cannot fail
	if _, err := f.Write(append(b, '\n')); err != nil {
		return fmt.Errorf("append history: %w", err)
	}
	return nil
}

// List returns a copy of the farmer's entries, newest first.
func (s *FileStore) List(farmerID string) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Entry(nil), s.entries[farmerID]...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

// TotalSaved sums the money protected across entries.
func TotalSaved(entries []Entry) float64 {
	total := 0.0
	for _, e := range entries {
		total += e.Saved
	}
	return total
}
