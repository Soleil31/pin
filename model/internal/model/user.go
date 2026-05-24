package model

import "time"

// User is a slim record tying a Telegram user to the bot.
type User struct {
	TgID                int64 `db:"tg_id"`
	OnboardingCompleted bool  `db:"onboarding_completed"`
}

// UserLifecycle tracks creation/update timestamps for a user record.
type UserLifecycle struct {
	UserTgID  int64     `db:"user_tg_id"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}
