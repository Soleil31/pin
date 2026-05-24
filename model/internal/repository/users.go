package repository

import (
	"context"
	"time"
)

// UpsertUser creates the user record on first contact and marks lifecycle timestamps.
// Idempotent: safe to call on every /start.
func (r *repository) UpsertUser(ctx context.Context, tgID int64) error {
	now := time.Now().UTC()

	const queryUser = `
		insert into users."user" (tg_id, onboarding_completed)
		values ($1, false)
		on conflict (tg_id) do nothing
	`
	if _, err := r.db.Exec(ctx, queryUser, tgID); err != nil {
		return err
	}

	const queryLifecycle = `
		insert into users.user_lifecycle (user_tg_id, created_at, updated_at)
		values ($1, $2, $2)
		on conflict (user_tg_id) do update set updated_at = excluded.updated_at
	`
	if _, err := r.db.Exec(ctx, queryLifecycle, tgID, now); err != nil {
		return err
	}
	return nil
}
