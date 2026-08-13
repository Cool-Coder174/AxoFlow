package workflow

import "github.com/google/uuid"

// newID returns a fresh UUID v4 as a string. Isolated so tests can shadow
// it later if determinism is ever required.
func newID() string {
	return uuid.New().String()
}
