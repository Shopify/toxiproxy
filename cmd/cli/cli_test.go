package main

import (
	"testing"
)

func TestParseAttributeSlice(t *testing.T) {
	attrs, err := parseAttributeSlice([]string{"latency=100", "label=slow"})
	if err != nil {
		t.Fatalf("unexpected error for valid attributes: %v", err)
	}
	if attrs["latency"] != float64(100) || attrs["label"] != "slow" {
		t.Fatalf("unexpected parsed attributes: %#v", attrs)
	}

	for _, bad := range []string{"latency", "=100", ""} {
		if _, err := parseAttributeSlice([]string{bad}); err == nil {
			t.Fatalf("expected error for malformed attribute %q, got nil", bad)
		}
	}
}
