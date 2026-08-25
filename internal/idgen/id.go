package idgen

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"
)

type Generator interface {
	New(prefix string) (string, error)
}

type Random struct{}

func (Random) New(prefix string) (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(bytes), nil
}

type Sequence struct {
	next atomic.Uint64
}

func NewSequence(start uint64) *Sequence {
	sequence := &Sequence{}
	sequence.next.Store(start)
	return sequence
}

func (s *Sequence) New(prefix string) (string, error) {
	value := s.next.Add(1)
	return fmt.Sprintf("%s_%08d", prefix, value), nil
}
