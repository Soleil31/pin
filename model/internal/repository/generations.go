package repository

import (
	"context"
	"time"

	"thesis/internal/model"
)

// CreateImageGeneration inserts a new users.image_generation row.
// task_id is unique; the INSERT will fail if the caller re-uses an id,
// which is the first layer of idempotent protection.
func (r *repository) CreateImageGeneration(ctx context.Context, rec model.CreateImageGenerationRecord) error {
	now := time.Now().UTC()

	const query = `
		insert into users.image_generation
			(task_id, user_tg_id, provider, purpose, prompt, status, retry_count, created_at, updated_at)
		values ($1, $2, $3, $4, $5, $6, 0, $7, $7)
	`
	_, err := r.db.Exec(ctx, query,
		rec.TaskID, rec.UserID, rec.Provider, rec.Purpose, rec.Prompt, rec.Status, now,
	)
	return err
}

// HasPinterestPinForTaskID implements level 1 of the five-level duplicate
// detection strategy: before spending tokens on a new generation, the caller
// checks whether this task_id already produced a pin.  One task_id → one pin.
//
// Cited in the thesis (section 2.1.3, Level 1).
func (r *repository) HasPinterestPinForTaskID(ctx context.Context, taskID string) (bool, error) {
	const query = `
		select exists (
			select 1
			from users.pinterest_pin
			where task_id = $1
		)
	`
	var exists bool
	if err := r.db.QueryRow(ctx, query, taskID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// UpdateGenerationStatus flips status and error_message in one atomic UPDATE.
func (r *repository) UpdateGenerationStatus(ctx context.Context, taskID, status string, errMsg *string) error {
	now := time.Now().UTC()

	const query = `
		update users.image_generation
		set status = $2,
		    error_message = $3,
		    updated_at = $4
		where task_id = $1
	`
	_, err := r.db.Exec(ctx, query, taskID, status, errMsg, now)
	return err
}

// IncrementGenerationRetryCount is called by the watchdog before re-queuing a task.
func (r *repository) IncrementGenerationRetryCount(ctx context.Context, taskID string) error {
	const query = `
		update users.image_generation
		set retry_count = retry_count + 1,
		    updated_at = now()
		where task_id = $1
	`
	_, err := r.db.Exec(ctx, query, taskID)
	return err
}

// ListStalePendingGenerations returns tasks that have been in a pending-like
// state for longer than threshold.  The watchdog loop consumes this list.
func (r *repository) ListStalePendingGenerations(ctx context.Context, threshold time.Duration, limit int) ([]model.StalePendingGeneration, error) {
	cutoff := time.Now().UTC().Add(-threshold)

	const query = `
		select
			task_id,
			user_tg_id,
			provider,
			purpose,
			prompt,
			retry_count,
			null::bigint as pinterest_autopost_campaign_id,
			created_at
		from users.image_generation
		where status in ('pending', 'processing')
			and updated_at < $1
			and retry_count < $2
		order by updated_at asc
		limit $3
	`
	rows, err := r.db.Query(ctx, query, cutoff, model.MaxGenerationRetries, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.StalePendingGeneration
	for rows.Next() {
		var s model.StalePendingGeneration
		if err := rows.Scan(
			&s.TaskID, &s.UserID, &s.Provider, &s.Purpose, &s.Prompt,
			&s.RetryCount, &s.PinterestAutopostCampaignID, &s.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
