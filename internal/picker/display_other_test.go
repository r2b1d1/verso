//go:build !linux

package picker

import "testing"

func TestNoDisplayCheck(t *testing.T) {
	if err := checkDisplay(); err != nil {
		t.Fatalf("checkDisplay: %v", err)
	}
}
