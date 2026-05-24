package model

import "time"

// Image generation provider identifiers.
const (
	ImageGenerationProviderNanobanana = "nanobanana"
)

// Image generation purposes.
const (
	ImageGenerationPurposeAutopost       = "pinterest_autopost"
	ImageGenerationPurposeOnboardingDemo = "onboarding_demo"
)

// Image generation statuses.
const (
	ImageGenerationStatusPending    = "pending"
	ImageGenerationStatusProcessing = "processing"
	ImageGenerationStatusReady      = "ready"
	ImageGenerationStatusPublished  = "published"
	ImageGenerationStatusFailed     = "failed"
)

// MaxGenerationRetries is the retry budget used by the watchdog.
const MaxGenerationRetries = 3

// CreateImageGenerationRecord is the input for repository.CreateUserImageGenerationRecord.
type CreateImageGenerationRecord struct {
	TaskID   string
	UserID   int64
	Provider string
	Purpose  string
	Prompt   string
	Status   string
}

// ImageGenerationMeta mirrors the users.image_generation row.
type ImageGenerationMeta struct {
	TaskID                      string    `db:"task_id"`
	UserID                      int64     `db:"user_tg_id"`
	PinterestAutopostCampaignID *int64    `db:"pinterest_autopost_campaign_id"`
	Provider                    string    `db:"provider"`
	Purpose                     string    `db:"purpose"`
	Prompt                      string    `db:"prompt"`
	GeneratedTitle              *string   `db:"generated_title"`
	GeneratedDescription        *string   `db:"generated_description"`
	Status                      string    `db:"status"`
	ResultJSON                  *string   `db:"result_json"`
	RetryCount                  int       `db:"retry_count"`
	CreatedAt                   time.Time `db:"created_at"`
	UpdatedAt                   time.Time `db:"updated_at"`
}

// StalePendingGeneration is returned by ListStalePendingGenerations and consumed by the watchdog.
type StalePendingGeneration struct {
	TaskID                      string    `db:"task_id"`
	UserID                      int64     `db:"user_tg_id"`
	Provider                    string    `db:"provider"`
	Purpose                     string    `db:"purpose"`
	Prompt                      string    `db:"prompt"`
	RetryCount                  int       `db:"retry_count"`
	PinterestAutopostCampaignID *int64    `db:"pinterest_autopost_campaign_id"`
	CreatedAt                   time.Time `db:"created_at"`
}
