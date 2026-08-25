package clock

import (
	"sync"
	"testing"
	"time"
)

func TestFakeClockSetAndAdvance(t *testing.T) {
	start := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	clock := NewFake(start)
	if got := clock.Now(); !got.Equal(start) {
		t.Fatalf("Now = %v", got)
	}
	clock.Advance(90 * time.Minute)
	if got := clock.Now(); !got.Equal(start.Add(90 * time.Minute)) {
		t.Fatalf("advanced Now = %v", got)
	}
	replacement := start.Add(24 * time.Hour)
	clock.Set(replacement)
	if got := clock.Now(); !got.Equal(replacement) {
		t.Fatalf("set Now = %v", got)
	}
}

func TestFakeClockConcurrentReaders(t *testing.T) {
	clock := NewFake(time.Unix(0, 0))
	var wait sync.WaitGroup
	for worker := 0; worker < 20; worker++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for index := 0; index < 100; index++ {
				_ = clock.Now()
			}
		}()
	}
	for index := 0; index < 100; index++ {
		clock.Advance(time.Millisecond)
	}
	wait.Wait()
	if got := clock.Now(); !got.Equal(time.Unix(0, 0).Add(100 * time.Millisecond)) {
		t.Fatalf("Now = %v", got)
	}
}

func TestRealClockIsCurrent(t *testing.T) {
	before := time.Now()
	got := (Real{}).Now()
	after := time.Now()
	if got.Before(before) || got.After(after) {
		t.Fatalf("real clock returned %v outside [%v,%v]", got, before, after)
	}
}
