package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"

	"thesis/internal/model"
	"thesis/pkg/kie"
	"thesis/pkg/pinterest/pintext"
)

const (
	// cooldownTTL is the in-memory analogue of the Redis TTL used in prod
	// for duplicate-detection level 4.  The prod window is typically 30 minutes;
	// we keep the same default here.
	cooldownTTL = 30 * time.Minute

	// doubleTapTTL protects against accidental double-presses on the publish button
	// (duplicate-detection level 5).
	doubleTapTTL = 10 * time.Second

	// kiePollTimeout caps the synchronous wait for KIE task completion.
	// On timeout we leave the record in 'processing' and let the watchdog recover it.
	kiePollTimeout = 90 * time.Second
	kiePollEvery   = 5 * time.Second
)

// AutopostResult summarises the outcome of one RunAutopostOnce call.
// The DuplicateLayer field names the layer that short-circuited the pass (if any);
// empty string means the pin was actually published.
type AutopostResult struct {
	CampaignID     int64
	TaskID         string
	PinID          string
	PinURL         string
	DuplicateLayer string
	DurationMs     int64
}

// CreateCampaignForDemo inserts a minimal campaign tied to the user's Pinterest account.
// Used by /publish so that a single slash command drives the full five-layer pipeline.
func (s *service) CreateCampaignForDemo(ctx context.Context, userID int64, boardID, prompt string) (int64, error) {
	acc, _, err := s.repo.GetPinterestTokenByUser(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("campaign: get pinterest account: %w", err)
	}

	camp := &model.Campaign{
		PinterestAccountID: acc.ID,
		UserID:             userID,
		Name:               "demo",
		Enabled:            true,
		BoardID:            boardID,
		Prompt:             prompt,
		DailyPins:          1,
	}
	if err := s.repo.CreateCampaign(ctx, camp); err != nil {
		return 0, fmt.Errorf("campaign: insert: %w", err)
	}
	return camp.ID, nil
}

// RunAutopostOnce runs one full generate→detect→publish pass for the given campaign.
// Every one of the five duplicate-detection layers from thesis section 2.1.3 is
// explicitly invoked and annotated in the code below.
func (s *service) RunAutopostOnce(ctx context.Context, campaignID int64) (*AutopostResult, error) {
	start := time.Now()
	log := s.logger.WithFields(logrus.Fields{"campaign_id": campaignID})

	// ------ Level 5: double-tap protection (thesis 2.1.3, Level 5) ------
	// A campaign ID is used as the de-duplication key; the prod bot keys on
	// the Telegram callback payload instead, but the mechanic is identical.
	dtKey := fmt.Sprintf("autopost:%d", campaignID)
	if !s.claimDoubleTap(dtKey) {
		return &AutopostResult{
			CampaignID:     campaignID,
			DuplicateLayer: "level5_double_tap",
			DurationMs:     time.Since(start).Milliseconds(),
		}, nil
	}

	camp, err := s.repo.GetCampaignByID(ctx, campaignID)
	if err != nil {
		return nil, fmt.Errorf("autopost: load campaign: %w", err)
	}

	// ------ Level 2: lease-based claiming (thesis 2.1.3, Level 2) ------
	// Atomic UPDATE: only one worker can flip next_run_at at a time.
	now := time.Now().UTC()
	leaseUntil := now.Add(2 * time.Minute)
	claimed, err := s.repo.TryClaimCampaignRun(ctx, campaignID, now, leaseUntil)
	if err != nil {
		return nil, fmt.Errorf("autopost: try claim: %w", err)
	}
	if !claimed {
		return &AutopostResult{
			CampaignID:     campaignID,
			DuplicateLayer: "level2_lease_claim",
			DurationMs:     time.Since(start).Milliseconds(),
		}, nil
	}

	// ------ Level 4: content cooldown (thesis 2.1.3, Level 4) ------
	// Key = account ID + SHA-256(prompt).  Prod uses Redis with TTL; here an in-memory map.
	cdKey := cooldownKey(camp.PinterestAccountID, camp.Prompt)
	if s.isInCooldown(cdKey) {
		return &AutopostResult{
			CampaignID:     campaignID,
			DuplicateLayer: "level4_cooldown",
			DurationMs:     time.Since(start).Milliseconds(),
		}, nil
	}

	// Mint a fresh idempotent task_id.  One task_id → one pin (Level 1 invariant).
	taskID := uuid.NewString()

	// ------ Level 1: per-task idempotency check (thesis 2.1.3, Level 1) ------
	// Sanity check — a brand-new UUID should never exist, but the call is cheap
	// and mirrors the production flow where recovery paths may retry the same task_id.
	exists, err := s.repo.HasPinterestPinForTaskID(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("autopost: has pin for task: %w", err)
	}
	if exists {
		return &AutopostResult{
			CampaignID:     campaignID,
			TaskID:         taskID,
			DuplicateLayer: "level1_has_pin_for_task_id",
			DurationMs:     time.Since(start).Milliseconds(),
		}, nil
	}

	// Record the intent to generate.  Failing here means the INSERT was rejected,
	// which only happens on task_id collision — another Level 1 safety net.
	if err := s.repo.CreateImageGeneration(ctx, model.CreateImageGenerationRecord{
		TaskID:   taskID,
		UserID:   camp.UserID,
		Provider: model.ImageGenerationProviderNanobanana,
		Purpose:  model.ImageGenerationPurposeAutopost,
		Prompt:   camp.Prompt,
		Status:   model.ImageGenerationStatusPending,
	}); err != nil {
		return nil, fmt.Errorf("autopost: create image generation: %w", err)
	}

	// ------ Level 3: sanitizeVariants inside pintext (thesis 2.1.3, Level 3) ------
	// GenerateTitles / GenerateDescriptions internally call sanitizeVariants(),
	// which drops duplicates, empties and over-length strings.
	titles, descriptions := s.generateTexts(ctx, camp)

	// Image generation through KIE nanobanana.
	imageURL, err := s.generateImage(ctx, taskID, camp.Prompt)
	if err != nil {
		errMsg := err.Error()
		_ = s.repo.UpdateGenerationStatus(ctx, taskID, model.ImageGenerationStatusFailed, &errMsg)
		return nil, fmt.Errorf("autopost: generate image: %w", err)
	}

	// Fetch account + token to publish the pin via Pinterest API v5.
	acc, tok, err := s.repo.GetPinterestTokenByUser(ctx, camp.UserID)
	if err != nil {
		errMsg := err.Error()
		_ = s.repo.UpdateGenerationStatus(ctx, taskID, model.ImageGenerationStatusFailed, &errMsg)
		return nil, fmt.Errorf("autopost: get pinterest token: %w", err)
	}
	_ = acc

	title := firstOrEmpty(titles)
	descr := firstOrEmpty(descriptions)
	pinResp, err := s.publishPinterestPin(ctx, tok.AccessToken, camp.BoardID, title, descr, imageURL)
	if err != nil {
		errMsg := err.Error()
		_ = s.repo.UpdateGenerationStatus(ctx, taskID, model.ImageGenerationStatusFailed, &errMsg)
		return nil, fmt.Errorf("autopost: publish pin: %w", err)
	}

	// Persist the pin row — Level 1 becomes self-enforcing from this point:
	// any subsequent HasPinterestPinForTaskID(taskID) will return true.
	pinTaskID := taskID
	pinTitle := title
	pinDescr := descr
	if _, err := s.repo.CreatePinterestPin(ctx, model.CreatePinRecord{
		PinterestAccountID:          camp.PinterestAccountID,
		PinterestAutopostCampaignID: &campaignID,
		PinID:                       pinResp.ID,
		PinURL:                      pinResp.URL,
		BoardID:                     camp.BoardID,
		TaskID:                      &pinTaskID,
		Title:                       &pinTitle,
		Description:                 &pinDescr,
	}); err != nil {
		log.WithError(err).Warn("autopost: failed to persist pinterest_pin row")
	}

	_ = s.repo.UpdateGenerationStatus(ctx, taskID, model.ImageGenerationStatusPublished, nil)

	// Set the cooldown bucket so the same content cannot be re-published within the window.
	s.setCooldown(cdKey)

	// Schedule the next tick for the campaign (simple: +24h / daily_pins).
	gap := 24 * time.Hour
	if camp.DailyPins > 0 {
		gap = 24 * time.Hour / time.Duration(camp.DailyPins)
	}
	_ = s.repo.UpdateCampaignRun(ctx, campaignID, time.Now().UTC(), time.Now().UTC().Add(gap))

	return &AutopostResult{
		CampaignID: campaignID,
		TaskID:     taskID,
		PinID:      pinResp.ID,
		PinURL:     pinResp.URL,
		DurationMs: time.Since(start).Milliseconds(),
	}, nil
}

// generateTexts is a thin wrapper around the pintext.Generator that hides
// the plumbing behind two short calls.  The sanitizeVariants work that
// realises Level 3 is buried inside the Generator.
func (s *service) generateTexts(ctx context.Context, camp *model.Campaign) ([]string, []string) {
	gen := pintext.NewGenerator()
	gen.GeminiClient = s.gemini

	titles, _ := gen.GenerateTitles(ctx, geminiAPIKeyFromClient(s.gemini), pintext.TitleRequest{
		Prompt: camp.Prompt, Variants: 3, MaxChars: 100,
	})
	title := firstOrEmpty(titles)

	descriptions, _ := gen.GenerateDescriptions(ctx, geminiAPIKeyFromClient(s.gemini), pintext.DescriptionRequest{
		Prompt: camp.Prompt, Title: title, Variants: 3, MaxChars: 500,
	})
	return titles, descriptions
}

// generateImage kicks off a KIE nanobanana task and waits (bounded) for the result.
// On timeout the caller will mark the generation processing; the watchdog takes it
// from there.
func (s *service) generateImage(ctx context.Context, taskID, prompt string) (string, error) {
	body := map[string]any{
		"model": "google/nanobanana",
		"input": map[string]any{
			"prompt":        prompt,
			"aspect_ratio":  "3:4",
			"output_format": "png",
		},
		"taskId": taskID,
	}
	payload, _ := json.Marshal(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.NanobananaURL, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.cfg.NanobananaToken)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("nanobanana create: %d: %s", resp.StatusCode, string(raw))
	}

	_ = s.repo.UpdateGenerationStatus(ctx, taskID, model.ImageGenerationStatusProcessing, nil)

	// Bounded synchronous poll.  The prod bot uses an async callback from KIE —
	// we cannot expose a public webhook URL from this bot reliably, so we poll.
	deadline := time.Now().Add(kiePollTimeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(kiePollEvery):
		}
		queryResp, err := kie.QueryTask(ctx, s.cfg.NanobananaToken, taskID)
		if err != nil {
			continue
		}
		data := queryResp.Data
		if data == nil {
			continue
		}
		if data.IsFailed() {
			return "", fmt.Errorf("nanobanana task %s failed", taskID)
		}
		if data.IsSuccess() && data.HasResult() {
			if len(data.ResultURLs) > 0 {
				return data.ResultURLs[0], nil
			}
			if data.ResultURL != "" {
				return data.ResultURL, nil
			}
		}
	}
	return "", fmt.Errorf("nanobanana task %s not completed in %s", taskID, kiePollTimeout)
}

// publishPinterestPin is the minimal POST /v5/pins call.
func (s *service) publishPinterestPin(ctx context.Context, accessToken, boardID, title, description, imageURL string) (*model.PinterestCreatePinResponse, error) {
	body := model.PinterestCreatePinRequest{
		BoardID:     boardID,
		Title:       title,
		Description: description,
		MediaSource: model.PinterestMediaSource{
			SourceType: model.PinterestMediaSourceTypeImageURL,
			URL:        imageURL,
		},
	}
	payload, _ := json.Marshal(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, model.PinterestPinsURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("pinterest publish: %d: %s", resp.StatusCode, string(raw))
	}

	var out model.PinterestCreatePinResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("pinterest publish: decode: %w", err)
	}
	return &out, nil
}

// --------- helpers for the in-memory cooldown and double-tap maps ---------

func cooldownKey(accountID int64, prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return fmt.Sprintf("%d:%s", accountID, hex.EncodeToString(sum[:8]))
}

func (s *service) isInCooldown(key string) bool {
	s.cooldownMu.Lock()
	defer s.cooldownMu.Unlock()
	exp, ok := s.cooldowns[key]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.cooldowns, key)
		return false
	}
	return true
}

func (s *service) setCooldown(key string) {
	s.cooldownMu.Lock()
	defer s.cooldownMu.Unlock()
	s.cooldowns[key] = time.Now().Add(cooldownTTL)
}

func (s *service) claimDoubleTap(key string) bool {
	s.doubleTapMu.Lock()
	defer s.doubleTapMu.Unlock()
	if exp, ok := s.doubleTaps[key]; ok && time.Now().Before(exp) {
		return false
	}
	s.doubleTaps[key] = time.Now().Add(doubleTapTTL)
	return true
}

func firstOrEmpty(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	return ss[0]
}

// geminiAPIKeyFromClient pulls the API key out of the gemini.Client through an
// unexported field via an accessor we add in client.go (see APIKey()).
func geminiAPIKeyFromClient(c any) string {
	type apiKeyer interface{ APIKey() string }
	if k, ok := c.(apiKeyer); ok {
		return k.APIKey()
	}
	return ""
}
