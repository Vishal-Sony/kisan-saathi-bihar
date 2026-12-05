package history

import (
	"path/filepath"
	"testing"
	"time"
)

func entry(farmer string, minute int, saved float64) Entry {
	return Entry{FarmerID: farmer, At: time.Date(2026, 12, 5, 12, minute, 0, 0, time.UTC), Module: "sell", Level: "bad", Headline: "h", Saved: saved}
}

func TestAddListAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, saved := range []float64{100, 250, 0} {
		if err := s.Add(entry("farmer-a", i, saved)); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Add(entry("farmer-b", 9, 999))
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	list := reopened.List("farmer-a")
	if len(list) != 3 || list[0].At.Minute() != 2 || TotalSaved(list) != 350 {
		t.Fatalf("got %+v", list)
	}
	if len(reopened.List("farmer-b")) != 1 || len(reopened.List("nobody")) != 0 {
		t.Fatal("farmers must not see each other's history")
	}
}

func TestLimitsAndValidation(t *testing.T) {
	s, _ := Open("")
	for i := 0; i < MaxPerFarmer+10; i++ {
		_ = s.Add(entry("f", i%60, 1))
	}
	if len(s.List("f")) != MaxPerFarmer {
		t.Fatalf("want %d entries, got %d", MaxPerFarmer, len(s.List("f")))
	}
	if err := s.Add(Entry{}); err == nil {
		t.Fatal("entries need a farmer id")
	}
}

func TestOpenMissingFileStartsEmpty(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "none.jsonl"))
	if err != nil || len(s.List("x")) != 0 {
		t.Fatalf("err %v", err)
	}
}
