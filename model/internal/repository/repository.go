// Package repository is the data-access layer of the thesis slim bot.
//
// All SQL is written against a single PostgreSQL database (schema "users")
// that mirrors the production boostpin schema but narrowed down to the
// tables relevant to the four theses of the diploma:
//
//   - users.user, users.pinterest_account, users.pinterest_token
//   - users.image_generation, users.ai_analysis, users.onboarding_composite_analysis
//   - users.pinterest_autopost_campaign, users.pinterest_pin
//
// The interface is intentionally small; the prod repository exposes ~200 methods.
package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"

	"thesis/internal/model"
)

// Repository is the aggregate interface used by the service layer.
type Repository interface {
	// Users
	UpsertUser(ctx context.Context, tgID int64) error

	// Pinterest accounts and tokens
	UpsertPinterestAccount(ctx context.Context, userTgID int64, pinterestUserID, username string) (*model.PinterestAccount, error)
	SavePinterestToken(ctx context.Context, accountID int64, resp model.PinterestTokenResponse) error
	GetPinterestTokenByUser(ctx context.Context, userTgID int64) (*model.PinterestAccount, *model.PinterestToken, error)

	// AI analyses (7 parallel agents)
	CreateAIAnalysis(ctx context.Context, a *model.AIAnalysis) error
	UpdateAIAnalysisStatus(ctx context.Context, id int64, status string, errMsg *string) error
	UpdateAIAnalysisResult(ctx context.Context, id int64, rawJSON, resultJSON string) error

	// Onboarding composite (parent record for 7 analyses)
	CreateOnboardingComposite(ctx context.Context, c *model.OnboardingCompositeAnalysis) error
	UpdateOnboardingCompositeField(ctx context.Context, id int64, field string, value int64) error
	SetOnboardingCompositeStatus(ctx context.Context, id int64, status string, completedAt *time.Time) error

	// Image generations — level 1 of duplicate detection lives here
	CreateImageGeneration(ctx context.Context, r model.CreateImageGenerationRecord) error
	HasPinterestPinForTaskID(ctx context.Context, taskID string) (bool, error)
	UpdateGenerationStatus(ctx context.Context, taskID, status string, errMsg *string) error
	IncrementGenerationRetryCount(ctx context.Context, taskID string) error
	ListStalePendingGenerations(ctx context.Context, threshold time.Duration, limit int) ([]model.StalePendingGeneration, error)

	// Campaigns — level 2 of duplicate detection lives here (TryClaim)
	CreateCampaign(ctx context.Context, c *model.Campaign) error
	GetCampaignByID(ctx context.Context, id int64) (*model.Campaign, error)
	ListDueCampaigns(ctx context.Context, now time.Time, limit int) ([]model.Campaign, error)
	TryClaimCampaignRun(ctx context.Context, campaignID int64, dueBefore, leaseUntil time.Time) (bool, error)
	UpdateCampaignRun(ctx context.Context, campaignID int64, lastPublishedAt time.Time, nextRunAt time.Time) error

	// Pins
	CreatePinterestPin(ctx context.Context, r model.CreatePinRecord) (int64, error)
}

// repository is the pgxpool-backed implementation.
type repository struct {
	db     *pgxpool.Pool
	logger *logrus.Logger
}

// New returns a Repository backed by the given pgxpool.
func New(db *pgxpool.Pool, logger *logrus.Logger) Repository {
	return &repository{db: db, logger: logger}
}
