package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/11DingKing/lushan-visit-pass-go/internal/domain"
	"github.com/11DingKing/lushan-visit-pass-go/internal/repository"
)

func (d *DB) ClaimJobs(ctx context.Context, owner string, now time.Time, lease time.Duration, limit int) ([]domain.OutboxJob, error) {
	d.jobMu.Lock()
	defer d.jobMu.Unlock()
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var claimed []domain.OutboxJob
	err := d.WithinTx(ctx, func(tx repository.Tx) error {
		concrete := tx.(*transaction)
		rows, err := concrete.tx.QueryContext(ctx, `SELECT id, kind, aggregate_id, payload_json, state, attempts, available_at, lease_owner, lease_until, last_error, created_at, updated_at FROM outbox_jobs WHERE (state = 'pending' OR (state = 'leased' AND lease_until <= ?)) AND available_at <= ? ORDER BY available_at, created_at LIMIT ?`, encodeTime(now), encodeTime(now), limit)
		if err != nil {
			return fmt.Errorf("select claimable jobs: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			job, err := scanJob(rows)
			if err != nil {
				return err
			}
			claimed = append(claimed, job)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		until := now.Add(lease)
		for index := range claimed {
			result, err := concrete.tx.ExecContext(ctx, `UPDATE outbox_jobs SET state = 'leased', lease_owner = ?, lease_until = ?, attempts = attempts + 1, updated_at = ? WHERE id = ? AND (state = 'pending' OR (state = 'leased' AND lease_until <= ?))`, owner, encodeTime(until), encodeTime(now), claimed[index].ID, encodeTime(now))
			if err != nil {
				return fmt.Errorf("lease job %s: %w", claimed[index].ID, err)
			}
			if err := expectOne(result, "outbox job"); err != nil {
				return err
			}
			claimed[index].State = domain.JobLeased
			claimed[index].LeaseOwner = owner
			claimed[index].LeaseUntil = &until
			claimed[index].Attempts++
		}
		return nil
	})
	return claimed, err
}

func scanJob(row scanner) (domain.OutboxJob, error) {
	var job domain.OutboxJob
	var state, available, created, updated string
	var owner, lease, lastError sql.NullString
	err := row.Scan(&job.ID, &job.Kind, &job.AggregateID, &job.PayloadJSON, &state, &job.Attempts, &available, &owner, &lease, &lastError, &created, &updated)
	if err != nil {
		return domain.OutboxJob{}, fmt.Errorf("scan outbox job: %w", err)
	}
	job.State = domain.JobState(state)
	job.LeaseOwner, job.LastError = owner.String, lastError.String
	if job.AvailableAt, err = decodeTime(available); err != nil {
		return domain.OutboxJob{}, err
	}
	if job.CreatedAt, err = decodeTime(created); err != nil {
		return domain.OutboxJob{}, err
	}
	if job.UpdatedAt, err = decodeTime(updated); err != nil {
		return domain.OutboxJob{}, err
	}
	if lease.Valid {
		value, parseErr := decodeTime(lease.String)
		job.LeaseUntil, err = &value, parseErr
	}
	return job, err
}

func (d *DB) CompleteJob(ctx context.Context, jobID, owner string, at time.Time) error {
	result, err := d.db.ExecContext(ctx, `UPDATE outbox_jobs SET state = 'completed', lease_owner = NULL, lease_until = NULL, last_error = NULL, updated_at = ? WHERE id = ? AND state = 'leased' AND lease_owner = ?`, encodeTime(at), jobID, owner)
	if err != nil {
		return classify(err, "complete outbox job")
	}
	return expectOne(result, "outbox job")
}

func (d *DB) RetryJob(ctx context.Context, jobID, owner, message string, availableAt, at time.Time, permanent bool) error {
	state := domain.JobPending
	if permanent {
		state = domain.JobFailed
	}
	result, err := d.db.ExecContext(ctx, `UPDATE outbox_jobs SET state = ?, available_at = ?, lease_owner = NULL, lease_until = NULL, last_error = ?, updated_at = ? WHERE id = ? AND state = 'leased' AND lease_owner = ?`, state, encodeTime(availableAt), message, encodeTime(at), jobID, owner)
	if err != nil {
		return classify(err, "retry outbox job")
	}
	return expectOne(result, "outbox job")
}
