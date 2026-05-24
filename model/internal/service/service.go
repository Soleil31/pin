// Package service contains the business logic of the thesis slim bot.
//
// Responsibilities:
//
//   - Onboarding: orchestration of seven parallel AI agents (thesis 2.1.2).
//   - Autopost: generation + publication cycle with five-level duplicate
//     detection (thesis 2.1.3).
//   - Watchdog: background recovery of stalled generations (thesis 2.1.2).
//   - Pinterest: OAuth 2.0 flow and Pinterest API v5 calls (thesis 2.1.4).
package service

import (
	"context"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/sirupsen/logrus"

	"thesis/internal/repository"
	"thesis/pkg/gemini"
	pinterestclient "thesis/pkg/pinterest/client"
)

// Config holds the external settings consumed by the service layer.
type Config struct {
	PinterestClientID     string
	PinterestClientSecret string
	PinterestRedirectURL  string
	PinterestScope        string
	BotUsername           string
	NanobananaURL         string
	NanobananaToken       string
	KieCallbackURL        string
}

// Service is the aggregate interface consumed by the handler layer.
type Service interface {
	UpsertUser(ctx context.Context, userID int64) error

	// Pinterest OAuth 2.0 (thesis 2.1.4).
	BuildPinterestAuthURL(userID int64) (string, error)
	HandlePinterestCallback(ctx context.Context, state, code string) (*PinterestConnectResult, error)

	// Onboarding: runs 7 parallel analyses through Gemini (thesis 2.1.2).
	RunOnboardingAnalyses(ctx context.Context, userID, accountID int64) (*OnboardingResult, error)

	// Autopost: one full generate→detect→publish pass (thesis 2.1.3).
	RunAutopostOnce(ctx context.Context, campaignID int64) (*AutopostResult, error)

	// CreateCampaignForDemo spins up a minimal campaign row so /publish can run end-to-end.
	CreateCampaignForDemo(ctx context.Context, userID int64, boardID, prompt string) (int64, error)

	// Watchdog: long-running goroutine (thesis 2.1.2).
	RunWatchdogLoop(ctx context.Context)
}

// service is the default implementation.
type service struct {
	cfg        Config
	logger     *logrus.Logger
	repo       repository.Repository
	gemini     *gemini.Client
	pinterest  *pinterestclient.Client
	tg         *bot.Bot
	httpClient httpClient

	// stateMu guards the OAuth state token → user ID map.
	stateMu sync.Mutex
	states  map[string]int64

	// cooldownMu guards in-memory duplicate-detection cooldowns
	// (thesis 2.1.3 level 4).  Production uses Redis TTL keys.
	cooldownMu sync.Mutex
	cooldowns  map[string]time.Time

	// doubleTapMu guards double-tap protection (thesis 2.1.3 level 5).
	doubleTapMu sync.Mutex
	doubleTaps  map[string]time.Time
}

// New constructs the service.
func New(
	cfg Config,
	logger *logrus.Logger,
	repo repository.Repository,
	gem *gemini.Client,
	pin *pinterestclient.Client,
	tg *bot.Bot,
) Service {
	return &service{
		cfg:        cfg,
		logger:     logger,
		repo:       repo,
		gemini:     gem,
		pinterest:  pin,
		tg:         tg,
		httpClient: defaultHTTPClient(),
		states:     make(map[string]int64),
		cooldowns:  make(map[string]time.Time),
		doubleTaps: make(map[string]time.Time),
	}
}

// UpsertUser is a thin wrapper to satisfy the Service interface; it defers to the repository.
func (s *service) UpsertUser(ctx context.Context, userID int64) error {
	return s.repo.UpsertUser(ctx, userID)
}
