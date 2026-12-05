// Package ai wraps the large language model behind a small interface so that
// advisors can be tested without network access.
package ai

import "context"

// Client generates a JSON answer for a prompt. Implementations must honour ctx deadlines.
type Client interface {
	// GenerateJSON sends a system instruction and a user prompt and returns raw JSON text.
	GenerateJSON(ctx context.Context, system, prompt string, schema map[string]any) (string, error)
}
