package ai

import "context"

// Fake is a deterministic Client for tests. It returns Response or Err and records the last prompt.
type Fake struct {
	Response   string
	Err        error
	LastPrompt string
}

// GenerateJSON returns the canned response, or blocks until ctx ends when Response is empty and Err is nil.
func (f *Fake) GenerateJSON(ctx context.Context, _, prompt string, _ map[string]any) (string, error) {
	f.LastPrompt = prompt
	if f.Err != nil {
		return "", f.Err
	}
	if f.Response == "" {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return f.Response, nil
}
