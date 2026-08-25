package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
)

const GenesisHash = "0000000000000000000000000000000000000000000000000000000000000000"

func Hash(event domain.AuditEvent) string {
	parts := []string{
		event.PreviousHash,
		event.ID,
		event.ActorID,
		event.Action,
		event.ObjectType,
		event.ObjectID,
		event.Result,
		event.RequestID,
		event.DetailsJSON,
		event.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(digest[:])
}

func Verify(events []domain.AuditEvent) error {
	previous := GenesisHash
	var lastSequence int64
	for index, event := range events {
		if index > 0 && event.Sequence != lastSequence+1 {
			return fmt.Errorf("audit sequence gap after %d", lastSequence)
		}
		if event.PreviousHash != previous {
			return fmt.Errorf("audit event %s previous hash mismatch", event.ID)
		}
		if computed := Hash(event); computed != event.EventHash {
			return fmt.Errorf("audit event %s hash mismatch", event.ID)
		}
		if _, err := strconv.ParseInt(strconv.FormatInt(event.Sequence, 10), 10, 64); err != nil {
			return fmt.Errorf("audit event %s invalid sequence: %w", event.ID, err)
		}
		previous = event.EventHash
		lastSequence = event.Sequence
	}
	return nil
}
