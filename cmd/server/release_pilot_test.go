//go:build server

package main

import (
	"testing"

	"github.com/google/uuid"
)

func TestParsePilotGyms(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	got := parsePilotGyms(" " + a.String() + ", no-es-uuid,," + b.String())
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("got %v, want [%s %s]", got, a, b)
	}
	if got := parsePilotGyms(""); len(got) != 0 {
		t.Fatalf("vacío → sin pilotos, got %v", got)
	}
}
