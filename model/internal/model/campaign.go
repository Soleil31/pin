package model

import "time"

// Campaign is a slim Pinterest autopost campaign for the thesis bot.
// The prod version is wider (affiliate, carousel, timezone windows); here we
// keep only the fields relevant to the four theses of the diploma:
// parallel agents, RAG, five-level duplicate detection, watchdog.
type Campaign struct {
	ID                 int64      `db:"id"`
	PinterestAccountID int64      `db:"pinterest_account_id"`
	UserID             int64      `db:"user_tg_id"`
	Name               string     `db:"name"`
	Enabled            bool       `db:"enabled"`
	BoardID            string     `db:"board_id"`
	Prompt             string     `db:"prompt"`
	TitleTemplate      *string    `db:"title_template"`
	DescriptionTemplate *string   `db:"description_template"`
	DailyPins          int        `db:"daily_pins"`
	NextRunAt          *time.Time `db:"next_run_at"`
	LastRunAt          *time.Time `db:"last_run_at"`
	LastPublishedAt    *time.Time `db:"last_published_at"`
	CreatedAt          time.Time  `db:"created_at"`
	UpdatedAt          time.Time  `db:"updated_at"`
}

// PinterestPin is a row in users.pinterest_pin — one record per published pin.
// The task_id field is the cornerstone of duplicate detection level 1.
type PinterestPin struct {
	ID                          int64     `db:"id"`
	PinterestAccountID          int64     `db:"pinterest_account_id"`
	PinterestAutopostCampaignID *int64    `db:"pinterest_autopost_campaign_id"`
	PinID                       string    `db:"pin_id"`
	PinURL                      string    `db:"pin_url"`
	BoardID                     string    `db:"board_id"`
	TaskID                      *string   `db:"task_id"`
	Title                       *string   `db:"title"`
	Description                 *string   `db:"description"`
	CreatedAt                   time.Time `db:"created_at"`
}

// CreatePinRecord is the input for repository.CreatePinterestPin.
type CreatePinRecord struct {
	PinterestAccountID          int64
	PinterestAutopostCampaignID *int64
	PinID                       string
	PinURL                      string
	BoardID                     string
	TaskID                      *string
	Title                       *string
	Description                 *string
}
