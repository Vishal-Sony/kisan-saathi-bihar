package ai

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFake(t *testing.T) {
	f := &Fake{Response: `{"ok":true}`}
	if got, err := f.GenerateJSON(context.Background(), "s", "p", nil); err != nil || got != `{"ok":true}` || f.LastPrompt != "p" {
		t.Fatalf("got %q %v", got, err)
	}
	f = &Fake{Err: errors.New("down")}
	if _, err := f.GenerateJSON(context.Background(), "", "", nil); err == nil {
		t.Fatal("want error")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := (&Fake{}).GenerateJSON(ctx, "", "", nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("empty fake should block until deadline, got %v", err)
	}
}
