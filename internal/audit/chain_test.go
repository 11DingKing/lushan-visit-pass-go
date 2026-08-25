package audit

import (
	"strings"
	"testing"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
)

func event(id, previous string, sequence int64, at time.Time) domain.AuditEvent {
	value := domain.AuditEvent{Sequence: sequence, ID: id, ActorID: "actor", Action: "reservation.create", ObjectType: "reservation", ObjectID: "res-1", Result: "success", RequestID: "req-1", DetailsJSON: `{"zone":"guling"}`, PreviousHash: previous, CreatedAt: at}
	value.EventHash = Hash(value)
	return value
}

func TestVerifyAcceptsValidChain(t *testing.T) {
	now := time.Date(2026, 8, 25, 10, 0, 0, 123, time.UTC)
	first := event("event-1", GenesisHash, 1, now)
	second := event("event-2", first.EventHash, 2, now.Add(time.Second))
	third := event("event-3", second.EventHash, 3, now.Add(2*time.Second))
	if err := Verify([]domain.AuditEvent{first, second, third}); err != nil {
		t.Fatalf("verify valid chain: %v", err)
	}
	if len(first.EventHash) != 64 {
		t.Fatalf("hash length = %d", len(first.EventHash))
	}
	if first.EventHash == second.EventHash {
		t.Fatal("distinct events have same hash")
	}
}

func TestVerifyRejectsTampering(t *testing.T) {
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	first := event("event-1", GenesisHash, 1, now)
	second := event("event-2", first.EventHash, 2, now.Add(time.Second))
	tests := []struct {
		name     string
		mutate   func([]domain.AuditEvent) []domain.AuditEvent
		contains string
	}{
		{"details changed", func(events []domain.AuditEvent) []domain.AuditEvent { events[0].DetailsJSON = `{}`; return events }, "hash mismatch"},
		{"wrong previous", func(events []domain.AuditEvent) []domain.AuditEvent {
			events[1].PreviousHash = GenesisHash
			return events
		}, "previous hash mismatch"},
		{"sequence gap", func(events []domain.AuditEvent) []domain.AuditEvent {
			events[1].Sequence = 4
			events[1].EventHash = Hash(events[1])
			return events
		}, "sequence gap"},
		{"action changed", func(events []domain.AuditEvent) []domain.AuditEvent { events[1].Action = "refund"; return events }, "hash mismatch"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			events := []domain.AuditEvent{first, second}
			err := Verify(test.mutate(events))
			if err == nil || !strings.Contains(err.Error(), test.contains) {
				t.Fatalf("error = %v, want %q", err, test.contains)
			}
		})
	}
}

func TestHashIncludesEverySecurityField(t *testing.T) {
	base := event("event", GenesisHash, 1, time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC))
	mutations := []func(*domain.AuditEvent){
		func(value *domain.AuditEvent) { value.PreviousHash = strings.Repeat("1", 64) },
		func(value *domain.AuditEvent) { value.ID = "other" },
		func(value *domain.AuditEvent) { value.ActorID = "other" },
		func(value *domain.AuditEvent) { value.Action = "other" },
		func(value *domain.AuditEvent) { value.ObjectType = "other" },
		func(value *domain.AuditEvent) { value.ObjectID = "other" },
		func(value *domain.AuditEvent) { value.Result = "denied" },
		func(value *domain.AuditEvent) { value.RequestID = "other" },
		func(value *domain.AuditEvent) { value.DetailsJSON = `{}` },
		func(value *domain.AuditEvent) { value.CreatedAt = value.CreatedAt.Add(time.Nanosecond) },
	}
	for index, mutate := range mutations {
		changed := base
		mutate(&changed)
		if Hash(changed) == base.EventHash {
			t.Fatalf("mutation %d did not affect hash", index)
		}
	}
}

func TestVerifyEmptyChain(t *testing.T) {
	if err := Verify(nil); err != nil {
		t.Fatalf("empty chain: %v", err)
	}
}
