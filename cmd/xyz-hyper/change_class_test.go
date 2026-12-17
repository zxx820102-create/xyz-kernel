package main

import "testing"

func TestClassifyChangedPathsConstitutionalHierarchy(t *testing.T) {
	cls, esc := ClassifyChangedPaths([]string{"cmd/xyz-hyper/onboard.go", "kernel/mmap_index.go"})
	if cls != ClassImplementation || len(esc) != 0 {
		t.Fatalf("expected implementation with 0 escalations, got %s %v", cls, esc)
	}

	cls, esc = ClassifyChangedPaths([]string{"cmd/xyz-hyper/onboard.go", "coverage.baseline"})
	if cls != ClassLaw || len(esc) != 1 {
		t.Fatalf("expected law escalation on coverage.baseline, got %s %v", cls, esc)
	}

	cls, esc = ClassifyChangedPaths([]string{"coverage.baseline", "kernel/healing/healing.go", "go.mod"})
	if cls != ClassConstitution || len(esc) != 3 {
		t.Fatalf("expected constitution escalation, got %s %v", cls, esc)
	}
}
