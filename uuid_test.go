package main

import (
	"regexp"
	"testing"
)

func TestNewUUIDv4(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		id, err := newUUIDv4()
		if err != nil {
			t.Fatalf("newUUIDv4: %v", err)
		}
		if !re.MatchString(id) {
			t.Fatalf("uuid %q is not a valid v4 uuid", id)
		}
		if seen[id] {
			t.Fatalf("duplicate uuid generated: %q", id)
		}
		seen[id] = true
	}
}
