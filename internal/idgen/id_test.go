package idgen

import (
	"strings"
	"sync"
	"testing"
)

func TestRandomIdentifiers(t *testing.T) {
	seen := make(map[string]struct{})
	for index := 0; index < 100; index++ {
		id, err := (Random{}).New("reservation")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(id, "reservation_") || len(id) != len("reservation_")+32 {
			t.Fatalf("unexpected id %q", id)
		}
		if _, exists := seen[id]; exists {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = struct{}{}
	}
}

func TestSequenceIsConcurrentAndMonotonic(t *testing.T) {
	sequence := NewSequence(40)
	results := make(chan string, 100)
	var wait sync.WaitGroup
	for index := 0; index < 100; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			value, err := sequence.New("id")
			if err != nil {
				t.Error(err)
				return
			}
			results <- value
		}()
	}
	wait.Wait()
	close(results)
	seen := make(map[string]bool)
	for value := range results {
		if seen[value] {
			t.Fatalf("duplicate %q", value)
		}
		seen[value] = true
	}
	if len(seen) != 100 {
		t.Fatalf("count = %d", len(seen))
	}
	if !seen["id_00000041"] || !seen["id_00000140"] {
		t.Fatalf("sequence endpoints absent: %#v", seen)
	}
}
