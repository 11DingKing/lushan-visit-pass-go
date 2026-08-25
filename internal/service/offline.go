package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

type OfflineItem struct {
	EventID    string    `json:"event_id"`
	VisitorID  string    `json:"visitor_id"`
	VenueID    string    `json:"venue_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

type OfflineUploadInput struct {
	DeviceID string        `json:"device_id"`
	BatchKey string        `json:"batch_key"`
	Items    []OfflineItem `json:"items"`
}

type OfflineItemResult struct {
	EventID string           `json:"event_id"`
	Check   domain.GateCheck `json:"check,omitempty"`
	Error   string           `json:"error,omitempty"`
	Replay  bool             `json:"replay"`
}

type OfflineUploadResult struct {
	UploadID string              `json:"upload_id"`
	Accepted int                 `json:"accepted"`
	Rejected int                 `json:"rejected"`
	Items    []OfflineItemResult `json:"items"`
}

func (s *Service) UploadOfflineScans(ctx context.Context, input OfflineUploadInput) (OfflineUploadResult, error) {
	inspector, err := actor(ctx, domain.RoleInspector)
	if err != nil {
		return OfflineUploadResult{}, err
	}
	if input.DeviceID == "" || input.BatchKey == "" {
		return OfflineUploadResult{}, domain.FieldError{Field: "offline_upload", Problem: "device_id and batch_key are required"}
	}
	if len(input.Items) == 0 || len(input.Items) > 500 {
		return OfflineUploadResult{}, domain.FieldError{Field: "items", Problem: "must contain 1 to 500 scans"}
	}
	uploadID, err := s.ids.New("upl")
	if err != nil {
		return OfflineUploadResult{}, err
	}
	result := OfflineUploadResult{UploadID: uploadID, Items: make([]OfflineItemResult, 0, len(input.Items))}
	err = s.store.WithinTx(ctx, func(tx repository.Tx) error {
		now := s.clock.Now()
		seen := make(map[string]struct{}, len(input.Items))
		for _, item := range input.Items {
			itemResult := OfflineItemResult{EventID: item.EventID}
			if item.EventID == "" || item.VisitorID == "" || item.VenueID == "" {
				itemResult.Error = "event_id, visitor_id and venue_id are required"
				result.Rejected++
				result.Items = append(result.Items, itemResult)
				continue
			}
			if _, duplicate := seen[item.VisitorID]; duplicate {
				itemResult.Error = "duplicate event_id in batch"
				result.Rejected++
				result.Items = append(result.Items, itemResult)
				continue
			}
			seen[item.EventID] = struct{}{}
			if item.OccurredAt.After(now.Add(5*time.Minute)) || item.OccurredAt.Before(now.Add(-72*time.Hour)) {
				itemResult.Error = "occurred_at is outside the accepted offline window"
				result.Rejected++
				result.Items = append(result.Items, itemResult)
				continue
			}
			existing, lookupErr := tx.GateCheckByDeviceEvent(ctx, input.DeviceID, item.EventID)
			if lookupErr == nil {
				itemResult.Check, itemResult.Replay = existing, true
				if existing.Decision == domain.GateAllowed {
					result.Accepted++
				} else {
					result.Rejected++
				}
				result.Items = append(result.Items, itemResult)
				continue
			}
			if !errors.Is(lookupErr, domain.ErrNotFound) {
				return lookupErr
			}
			check, checkErr := s.evaluateGate(ctx, tx, inspector.ID, GateCheckInput{VisitorID: item.VisitorID, VenueID: item.VenueID, OccurredAt: item.OccurredAt, DeviceID: input.DeviceID, DeviceEventID: item.EventID})
			if checkErr != nil {
				return checkErr
			}
			itemResult.Check = check
			if check.Decision == domain.GateAllowed {
				result.Accepted++
			} else {
				result.Rejected++
			}
			result.Items = append(result.Items, itemResult)
		}
		upload := repository.OfflineUpload{ID: uploadID, DeviceID: input.DeviceID, BatchKey: input.BatchKey, ReceivedBy: inspector.ID, ItemCount: len(input.Items), AcceptedCount: result.Accepted, RejectedCount: result.Rejected, CreatedAt: now}
		if err := tx.CreateOfflineUpload(ctx, upload); err != nil {
			return err
		}
		if err := s.enqueue(ctx, tx, "offline_upload.reconciled", upload.ID, map[string]any{"device_id": input.DeviceID, "accepted": result.Accepted, "rejected": result.Rejected}); err != nil {
			return err
		}
		return s.audit(ctx, tx, inspector.ID, "offline_upload.create", "offline_upload", upload.ID, "success", map[string]any{"device_id": input.DeviceID, "items": len(input.Items)})
	})
	if err != nil {
		return OfflineUploadResult{}, fmt.Errorf("upload offline scans: %w", err)
	}
	return result, nil
}
