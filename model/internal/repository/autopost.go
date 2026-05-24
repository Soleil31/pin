package repository

import (
	"context"
	"time"

	"thesis/internal/model"
)

// CreateCampaign inserts a new users.pinterest_autopost_campaign row.
func (r *repository) CreateCampaign(ctx context.Context, c *model.Campaign) error {
	now := time.Now().UTC()
	if c.NextRunAt == nil {
		next := now
		c.NextRunAt = &next
	}

	const query = `
		insert into users.pinterest_autopost_campaign
			(pinterest_account_id, user_tg_id, name, enabled, board_id,
			 prompt, title_template, description_template,
			 daily_pins, next_run_at, created_at, updated_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
		returning id, created_at, updated_at
	`
	row := r.db.QueryRow(ctx, query,
		c.PinterestAccountID, c.UserID, c.Name, c.Enabled, c.BoardID,
		c.Prompt, c.TitleTemplate, c.DescriptionTemplate,
		c.DailyPins, c.NextRunAt, now,
	)
	return row.Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
}

// GetCampaignByID fetches a single campaign by primary key.
func (r *repository) GetCampaignByID(ctx context.Context, id int64) (*model.Campaign, error) {
	const query = `
		select id, pinterest_account_id, user_tg_id, name, enabled, board_id,
		       prompt, title_template, description_template,
		       daily_pins, next_run_at, last_run_at, last_published_at,
		       created_at, updated_at
		from users.pinterest_autopost_campaign
		where id = $1
	`
	var c model.Campaign
	row := r.db.QueryRow(ctx, query, id)
	err := row.Scan(
		&c.ID, &c.PinterestAccountID, &c.UserID, &c.Name, &c.Enabled, &c.BoardID,
		&c.Prompt, &c.TitleTemplate, &c.DescriptionTemplate,
		&c.DailyPins, &c.NextRunAt, &c.LastRunAt, &c.LastPublishedAt,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ListDueCampaigns returns enabled campaigns whose next_run_at has passed.
func (r *repository) ListDueCampaigns(ctx context.Context, now time.Time, limit int) ([]model.Campaign, error) {
	const query = `
		select id, pinterest_account_id, user_tg_id, name, enabled, board_id,
		       prompt, title_template, description_template,
		       daily_pins, next_run_at, last_run_at, last_published_at,
		       created_at, updated_at
		from users.pinterest_autopost_campaign
		where enabled = true
			and next_run_at is not null
			and next_run_at <= $1
		order by next_run_at asc
		limit $2
	`
	rows, err := r.db.Query(ctx, query, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Campaign
	for rows.Next() {
		var c model.Campaign
		if err := rows.Scan(
			&c.ID, &c.PinterestAccountID, &c.UserID, &c.Name, &c.Enabled, &c.BoardID,
			&c.Prompt, &c.TitleTemplate, &c.DescriptionTemplate,
			&c.DailyPins, &c.NextRunAt, &c.LastRunAt, &c.LastPublishedAt,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// TryClaimCampaignRun implements level 2 of duplicate detection:
// lease-based claiming.  The UPDATE is atomic — only one worker succeeds,
// others see RowsAffected() == 0 and skip the tick.
//
// Cited in the thesis (section 2.1.3, Level 2).
func (r *repository) TryClaimCampaignRun(ctx context.Context, campaignID int64, dueBefore, leaseUntil time.Time) (bool, error) {
	const query = `
		update users.pinterest_autopost_campaign
		set next_run_at = $2,
		    last_run_at = $3,
		    updated_at = now()
		where id = $1
			and enabled = true
			and next_run_at is not null
			and next_run_at <= $3
	`
	tag, err := r.db.Exec(ctx, query, campaignID, leaseUntil, dueBefore)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// UpdateCampaignRun is called after a successful publish to schedule the next tick.
func (r *repository) UpdateCampaignRun(ctx context.Context, campaignID int64, lastPublishedAt, nextRunAt time.Time) error {
	const query = `
		update users.pinterest_autopost_campaign
		set last_published_at = $2,
		    next_run_at = $3,
		    updated_at = now()
		where id = $1
	`
	_, err := r.db.Exec(ctx, query, campaignID, lastPublishedAt, nextRunAt)
	return err
}

// CreatePinterestPin inserts a row into users.pinterest_pin.
// Pairs with HasPinterestPinForTaskID (level 1 of duplicate detection).
func (r *repository) CreatePinterestPin(ctx context.Context, rec model.CreatePinRecord) (int64, error) {
	now := time.Now().UTC()

	const query = `
		insert into users.pinterest_pin
			(pinterest_account_id, pinterest_autopost_campaign_id,
			 pin_id, pin_url, board_id, task_id,
			 title, description, created_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		returning id
	`
	var id int64
	row := r.db.QueryRow(ctx, query,
		rec.PinterestAccountID, rec.PinterestAutopostCampaignID,
		rec.PinID, rec.PinURL, rec.BoardID, rec.TaskID,
		rec.Title, rec.Description, now,
	)
	if err := row.Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}
