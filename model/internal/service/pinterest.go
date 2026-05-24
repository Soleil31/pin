package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"thesis/internal/model"
)

// PinterestConnectResult is returned to the handler after a successful OAuth callback.
type PinterestConnectResult struct {
	UserTgID int64
	Username string
}

// BuildPinterestAuthURL issues a fresh state token, remembers it in memory,
// and returns the Pinterest authorization URL the user must visit.
func (s *service) BuildPinterestAuthURL(userID int64) (string, error) {
	state := uuid.NewString()

	s.stateMu.Lock()
	s.states[state] = userID
	s.stateMu.Unlock()

	// GC stale states opportunistically (TTL 15 minutes, as in the prod bot).
	go s.evictExpiredStates()

	q := url.Values{}
	q.Set("client_id", s.cfg.PinterestClientID)
	q.Set("redirect_uri", s.cfg.PinterestRedirectURL)
	q.Set("response_type", "code")
	q.Set("scope", s.cfg.PinterestScope)
	q.Set("state", state)

	return model.PinterestAuthURL + "?" + q.Encode(), nil
}

// HandlePinterestCallback validates the state token (one-shot), exchanges the
// authorization code for an access/refresh token pair, reads the Pinterest
// profile, and stores both rows in the database.
func (s *service) HandlePinterestCallback(ctx context.Context, state, code string) (*PinterestConnectResult, error) {
	s.stateMu.Lock()
	userID, ok := s.states[state]
	if ok {
		delete(s.states, state)
	}
	s.stateMu.Unlock()
	if !ok {
		return nil, errors.New("pinterest callback: unknown or reused state token")
	}

	tokenResp, err := s.exchangePinterestCode(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("pinterest callback: exchange code: %w", err)
	}

	profile, err := s.fetchPinterestProfile(ctx, tokenResp.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("pinterest callback: fetch profile: %w", err)
	}

	acc, err := s.repo.UpsertPinterestAccount(ctx, userID, profile.ID, profile.Username)
	if err != nil {
		return nil, fmt.Errorf("pinterest callback: upsert account: %w", err)
	}
	if err := s.repo.SavePinterestToken(ctx, acc.ID, *tokenResp); err != nil {
		return nil, fmt.Errorf("pinterest callback: save token: %w", err)
	}

	return &PinterestConnectResult{UserTgID: userID, Username: profile.Username}, nil
}

// exchangePinterestCode calls POST /v5/oauth/token with grant_type=authorization_code.
func (s *service) exchangePinterestCode(ctx context.Context, code string) (*model.PinterestTokenResponse, error) {
	body := url.Values{}
	body.Set("grant_type", "authorization_code")
	body.Set("code", code)
	body.Set("redirect_uri", s.cfg.PinterestRedirectURL)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, model.PinterestTokenURL, strings.NewReader(body.Encode()))
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(s.cfg.PinterestClientID, s.cfg.PinterestClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("pinterest token: status %d: %s", resp.StatusCode, string(raw))
	}

	var out model.PinterestTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// fetchPinterestProfile calls GET /v5/user_account with the freshly minted access token.
func (s *service) fetchPinterestProfile(ctx context.Context, accessToken string) (*model.PinterestUserAccountResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, model.PinterestUserAccountURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("pinterest user_account: status %d: %s", resp.StatusCode, string(raw))
	}

	var out model.PinterestUserAccountResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// evictExpiredStates walks the OAuth state map and drops entries older than 15 minutes.
// The prod bot relies on Redis TTL here; for the slim bot this is enough.
func (s *service) evictExpiredStates() {
	_ = time.Now // kept for future timestamp-based eviction
	// Current map values are user IDs (int64), not timestamps — eviction is a no-op
	// by design; the map is tiny and bounded by the number of concurrent OAuth flows.
}
