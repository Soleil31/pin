package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"thesis/pkg/pinterest/apierror"
	"thesis/pkg/pinterest/model"
)

const (
	authURL               = "https://www.pinterest.com/oauth/"
	defaultTokenURL       = "https://api.pinterest.com/v5/oauth/token"
	sandboxTokenURL       = "https://api-sandbox.pinterest.com/v5/oauth/token"
	defaultAPIBase        = "https://api.pinterest.com/v5"
	sandboxAPIBase        = "https://api-sandbox.pinterest.com/v5"
)

type Client struct {
	httpClient *http.Client
	apiBase    string
	tokenURL   string
}

type Option func(*Client)

func WithHTTPClient(c *http.Client) Option {
	return func(cl *Client) {
		if c != nil {
			cl.httpClient = c
		}
	}
}

// WithSandbox switches the client to Pinterest Sandbox API.
func WithSandbox() Option {
	return func(cl *Client) {
		cl.apiBase = sandboxAPIBase
		cl.tokenURL = sandboxTokenURL
	}
}

func New(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		apiBase:  defaultAPIBase,
		tokenURL: defaultTokenURL,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func AuthURL() string {
	return authURL
}

func (c *Client) ExchangeCode(ctx context.Context, clientID, clientSecret, redirectURI, code string) (*model.PinterestTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", redirectURI)

	respBody, status, err := c.doForm(ctx, c.tokenURL, clientID, clientSecret, form)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var token model.PinterestTokenResponse
	if err := json.Unmarshal(respBody, &token); err != nil {
		return nil, err
	}
	if token.AccessToken == "" || token.RefreshToken == "" {
		return nil, fmt.Errorf("pinterest: empty token in response")
	}
	return &token, nil
}

func (c *Client) RefreshToken(ctx context.Context, clientID, clientSecret, refreshToken string) (*model.PinterestTokenResponse, error) {
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)

	respBody, status, err := c.doForm(ctx, c.tokenURL, clientID, clientSecret, form)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var token model.PinterestTokenResponse
	if err := json.Unmarshal(respBody, &token); err != nil {
		return nil, err
	}
	if token.AccessToken == "" || token.RefreshToken == "" {
		return nil, fmt.Errorf("pinterest: empty token in response")
	}
	return &token, nil
}

func (c *Client) CreatePin(ctx context.Context, accessToken string, reqBody model.PinterestCreatePinRequest) (*model.PinterestCreatePinResponse, error) {
	respBody, status, err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/pins", accessToken, reqBody)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, apierror.Parse(status, respBody)
	}

	var pinResp model.PinterestCreatePinResponse
	if err := json.Unmarshal(respBody, &pinResp); err != nil {
		return nil, err
	}
	return &pinResp, nil
}

// CreateBoard creates a new board.
func (c *Client) CreateBoard(ctx context.Context, accessToken string, req *model.CreateBoardRequest) (*model.PinterestBoard, error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, fmt.Errorf("pinterest: board name is required")
	}

	respBody, status, err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/boards", accessToken, req)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return nil, apierror.Parse(status, respBody)
	}

	var board model.PinterestBoard
	if err := json.Unmarshal(respBody, &board); err != nil {
		return nil, err
	}
	return &board, nil
}

// GetBoard retrieves a board by ID accessible to the operation user_account.
func (c *Client) GetBoard(ctx context.Context, accessToken, boardID string) (*model.PinterestBoard, error) {
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}

	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID)
	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var board model.PinterestBoard
	if err := json.Unmarshal(respBody, &board); err != nil {
		return nil, err
	}
	return &board, nil
}

// DeleteBoard deletes a board by ID.
func (c *Client) DeleteBoard(ctx context.Context, accessToken, boardID string) error {
	if strings.TrimSpace(boardID) == "" {
		return fmt.Errorf("pinterest: board id is required")
	}

	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID)

	respBody, status, err := c.doJSON(ctx, http.MethodDelete, reqURL, accessToken, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusNoContent {
		return apierror.Parse(status, respBody)
	}
	return nil
}

// DeletePin deletes a pin by ID. Can be used to cancel scheduled pins.
func (c *Client) DeletePin(ctx context.Context, accessToken, pinID string) error {
	if strings.TrimSpace(pinID) == "" {
		return fmt.Errorf("pinterest: pin id is required")
	}

	reqURL := c.apiBase + "/pins/" + url.PathEscape(pinID)

	respBody, status, err := c.doJSON(ctx, http.MethodDelete, reqURL, accessToken, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusNoContent {
		return apierror.Parse(status, respBody)
	}
	return nil
}

func (c *Client) ListBoards(ctx context.Context, accessToken string, pageSize int, bookmark string) (*model.PinterestBoardsResponse, error) {
	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}
	reqURL := c.apiBase + "/boards"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var boardsResp model.PinterestBoardsResponse
	if err := json.Unmarshal(respBody, &boardsResp); err != nil {
		return nil, err
	}
	return &boardsResp, nil
}

func (c *Client) UpdateBoard(ctx context.Context, accessToken, boardID string, req *model.UpdateBoardRequest) (*model.PinterestBoard, error) {
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}

	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID)

	respBody, status, err := c.doJSON(ctx, http.MethodPatch, reqURL, accessToken, req)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var board model.PinterestBoard
	if err := json.Unmarshal(respBody, &board); err != nil {
		return nil, err
	}
	return &board, nil
}

func (c *Client) ListBoardSections(ctx context.Context, accessToken, boardID string, pageSize int, bookmark string) (*model.PinterestBoardSectionsResponse, error) {
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}

	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}
	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID) + "/sections"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var sectionsResp model.PinterestBoardSectionsResponse
	if err := json.Unmarshal(respBody, &sectionsResp); err != nil {
		return nil, err
	}
	return &sectionsResp, nil
}

// CreateBoardSection creates a new section on a board.
func (c *Client) CreateBoardSection(ctx context.Context, accessToken, boardID, name string) (*model.PinterestBoardSection, error) {
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("pinterest: section name is required")
	}

	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID) + "/sections"
	body := map[string]string{"name": name}

	respBody, status, err := c.doJSON(ctx, http.MethodPost, reqURL, accessToken, body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return nil, apierror.Parse(status, respBody)
	}

	var section model.PinterestBoardSection
	if err := json.Unmarshal(respBody, &section); err != nil {
		return nil, err
	}
	return &section, nil
}

// UpdateBoardSection updates a board section name.
func (c *Client) UpdateBoardSection(ctx context.Context, accessToken, boardID, sectionID, name string) (*model.PinterestBoardSection, error) {
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}
	if strings.TrimSpace(sectionID) == "" {
		return nil, fmt.Errorf("pinterest: section id is required")
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("pinterest: section name is required")
	}

	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID) + "/sections/" + url.PathEscape(sectionID)
	body := map[string]string{"name": name}

	respBody, status, err := c.doJSON(ctx, http.MethodPatch, reqURL, accessToken, body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var section model.PinterestBoardSection
	if err := json.Unmarshal(respBody, &section); err != nil {
		return nil, err
	}
	return &section, nil
}

// DeleteBoardSection deletes a board section.
func (c *Client) DeleteBoardSection(ctx context.Context, accessToken, boardID, sectionID string) error {
	if strings.TrimSpace(boardID) == "" {
		return fmt.Errorf("pinterest: board id is required")
	}
	if strings.TrimSpace(sectionID) == "" {
		return fmt.Errorf("pinterest: section id is required")
	}

	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID) + "/sections/" + url.PathEscape(sectionID)

	respBody, status, err := c.doJSON(ctx, http.MethodDelete, reqURL, accessToken, nil)
	if err != nil {
		return err
	}
	if status != http.StatusOK && status != http.StatusNoContent {
		return apierror.Parse(status, respBody)
	}
	return nil
}

// ListBoardSectionPins returns pins in a board section.
func (c *Client) ListBoardSectionPins(ctx context.Context, accessToken, boardID, sectionID string, pageSize int, bookmark string) (*model.PinterestPinsResponse, error) {
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}
	if strings.TrimSpace(sectionID) == "" {
		return nil, fmt.Errorf("pinterest: section id is required")
	}

	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}
	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID) + "/sections/" + url.PathEscape(sectionID) + "/pins"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var pinsResp model.PinterestPinsResponse
	if err := json.Unmarshal(respBody, &pinsResp); err != nil {
		return nil, err
	}
	return &pinsResp, nil
}

func (c *Client) RegisterMedia(ctx context.Context, accessToken, mediaType string) (*model.PinterestRegisterMediaResponse, error) {
	body := map[string]string{
		"media_type": mediaType,
	}
	respBody, status, err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/media", accessToken, body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return nil, apierror.Parse(status, respBody)
	}

	var reg model.PinterestRegisterMediaResponse
	if err := json.Unmarshal(respBody, &reg); err != nil {
		return nil, err
	}
	if reg.ID == "" {
		reg.ID = reg.MediaID
	}
	if reg.ID == "" || reg.UploadURL == "" || len(reg.UploadParams) == 0 {
		return nil, fmt.Errorf("pinterest: invalid media register response")
	}
	reg.UploadURL = normalizeURLScheme(reg.UploadURL)
	return &reg, nil
}

func (c *Client) UploadMediaFile(ctx context.Context, uploadURL string, uploadParams map[string]string, filePath string) error {
	if strings.TrimSpace(filePath) == "" {
		return fmt.Errorf("pinterest: file path is required")
	}
	if len(uploadParams) == 0 {
		return fmt.Errorf("pinterest: upload parameters are required")
	}
	uploadURL = normalizeURLScheme(uploadURL)

	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}

	bodyReader, contentType, contentLength, err := multipartBodyForFile(uploadParams, "file", info.Name(), file, info.Size())
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, uploadURL, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	req.ContentLength = contentLength

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		respBody, _ := io.ReadAll(resp.Body)
		return apierror.Parse(resp.StatusCode, respBody)
	}
	return nil
}

func (c *Client) ListMedia(ctx context.Context, accessToken string, pageSize int, bookmark string) (*model.PinterestMediaListResponse, error) {
	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}

	reqURL := c.apiBase + "/media"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.PinterestMediaListResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) GetMediaStatus(ctx context.Context, accessToken, mediaID string) (*model.PinterestMediaStatusResponse, error) {
	if strings.TrimSpace(mediaID) == "" {
		return nil, fmt.Errorf("pinterest: media id is required")
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/media/"+url.PathEscape(mediaID), accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var st model.PinterestMediaStatusResponse
	if err := json.Unmarshal(respBody, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (c *Client) WaitMediaSucceeded(ctx context.Context, accessToken, mediaID string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("pinterest: media processing timeout, media_id=%s", mediaID)
		case <-ticker.C:
			st, err := c.GetMediaStatus(ctx, accessToken, mediaID)
			if err != nil {
				return err
			}

			switch strings.ToUpper(strings.TrimSpace(st.Status)) {
			case "SUCCEEDED":
				return nil
			case "FAILED":
				return fmt.Errorf("pinterest: media processing failed, media_id=%s", mediaID)
			default:
			}
		}
	}
}

// GetUserAccount returns the authenticated user's account information.
func (c *Client) GetUserAccount(ctx context.Context, accessToken string) (*model.PinterestUserAccount, error) {
	respBody, status, err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/user_account", accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var user model.PinterestUserAccount
	if err := json.Unmarshal(respBody, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// GetPin returns a specific pin by ID.
func (c *Client) GetPin(ctx context.Context, accessToken, pinID string) (*model.PinterestPin, error) {
	if strings.TrimSpace(pinID) == "" {
		return nil, fmt.Errorf("pinterest: pin id is required")
	}

	reqURL := c.apiBase + "/pins/" + url.PathEscape(pinID)

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var pin model.PinterestPin
	if err := json.Unmarshal(respBody, &pin); err != nil {
		return nil, err
	}
	return &pin, nil
}

// UpdatePin updates an existing pin.
func (c *Client) UpdatePin(ctx context.Context, accessToken, pinID string, req *model.UpdatePinRequest) (*model.PinterestPin, error) {
	if strings.TrimSpace(pinID) == "" {
		return nil, fmt.Errorf("pinterest: pin id is required")
	}

	reqURL := c.apiBase + "/pins/" + url.PathEscape(pinID)

	respBody, status, err := c.doJSON(ctx, http.MethodPatch, reqURL, accessToken, req)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var pin model.PinterestPin
	if err := json.Unmarshal(respBody, &pin); err != nil {
		return nil, err
	}
	return &pin, nil
}

// CreateCarouselPin creates a carousel pin with multiple images.
func (c *Client) CreateCarouselPin(ctx context.Context, accessToken string, reqBody model.PinterestCreateCarouselPinRequest) (*model.PinterestCreatePinResponse, error) {
	respBody, status, err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/pins", accessToken, reqBody)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, apierror.Parse(status, respBody)
	}

	var pinResp model.PinterestCreatePinResponse
	if err := json.Unmarshal(respBody, &pinResp); err != nil {
		return nil, err
	}
	return &pinResp, nil
}

// GetTopPins returns top performing pins for the authenticated user's account.
func (c *Client) GetTopPins(ctx context.Context, accessToken string, startDate, endDate time.Time, sortBy string, numPins int) (*model.TopPinsResponse, error) {
	q := url.Values{}
	q.Set("start_date", startDate.Format("2006-01-02"))
	q.Set("end_date", endDate.Format("2006-01-02"))
	q.Set("sort_by", sortBy)
	if numPins > 0 {
		q.Set("num_of_pins", fmt.Sprintf("%d", numPins))
	}
	q.Set("metric_types", "ENGAGEMENT,IMPRESSION,SAVE,PIN_CLICK,OUTBOUND_CLICK")

	reqURL := c.apiBase + "/user_account/analytics/top_pins?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.TopPinsResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetTopVideoPins returns top performing video pins.
func (c *Client) GetTopVideoPins(ctx context.Context, accessToken string, startDate, endDate time.Time, sortBy string, numPins int) (*model.TopPinsResponse, error) {
	q := url.Values{}
	q.Set("start_date", startDate.Format("2006-01-02"))
	q.Set("end_date", endDate.Format("2006-01-02"))
	q.Set("sort_by", sortBy)
	if numPins > 0 {
		q.Set("num_of_pins", fmt.Sprintf("%d", numPins))
	}
	q.Set("metric_types", "IMPRESSION,SAVE,VIDEO_MRC_VIEW,VIDEO_AVG_WATCH_TIME,OUTBOUND_CLICK")

	reqURL := c.apiBase + "/user_account/analytics/top_video_pins?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.TopPinsResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetPinsAnalytics returns analytics for multiple pins (up to 100) in one API call.
func (c *Client) GetPinsAnalytics(ctx context.Context, accessToken string, pinIDs []string, startDate, endDate time.Time, metricTypes []string) (map[string]map[string]float64, error) {
	if len(pinIDs) == 0 {
		return nil, fmt.Errorf("pinterest: at least one pin_id is required")
	}
	if len(pinIDs) > 100 {
		return nil, fmt.Errorf("pinterest: max 100 pin_ids allowed, got %d", len(pinIDs))
	}

	q := url.Values{}
	q.Set("pin_ids", strings.Join(pinIDs, ","))
	q.Set("start_date", startDate.Format("2006-01-02"))
	q.Set("end_date", endDate.Format("2006-01-02"))
	q.Set("metric_types", strings.Join(metricTypes, ","))
	q.Set("app_types", "ALL")
	q.Set("split_field", "NO_SPLIT")

	reqURL := c.apiBase + "/pins/analytics?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("pinterest: get pins analytics failed, status=%d: %s", status, string(respBody))
	}

	// Response is a JSON object keyed by pin ID, each value containing summary_metrics.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(respBody, &raw); err != nil {
		return nil, fmt.Errorf("pinterest: failed to parse pins analytics response: %w", err)
	}

	result := make(map[string]map[string]float64, len(raw))
	for pinID, pinData := range raw {
		var pinAnalytics any
		if err := json.Unmarshal(pinData, &pinAnalytics); err != nil {
			continue
		}
		metrics := extractBatchPinMetrics(pinAnalytics)
		if len(metrics) > 0 {
			result[pinID] = metrics
		}
	}

	return result, nil
}

// extractBatchPinMetrics walks the per-pin analytics JSON to find summary_metrics.
func extractBatchPinMetrics(raw any) map[string]float64 {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil
	}

	// Try summary_metrics first (most common path).
	if sm, ok := m["summary_metrics"]; ok {
		if smMap, ok := sm.(map[string]any); ok {
			return parseMetricMap(smMap)
		}
	}

	// Walk deeper: look in "all" or "data" containers.
	for _, key := range []string{"all", "data"} {
		if v, ok := m[key]; ok {
			if sub, ok := v.(map[string]any); ok {
				if sm, ok := sub["summary_metrics"]; ok {
					if smMap, ok := sm.(map[string]any); ok {
						return parseMetricMap(smMap)
					}
				}
			}
		}
	}

	// Fallback: try the top-level map itself as metrics.
	return parseMetricMap(m)
}

func parseMetricMap(m map[string]any) map[string]float64 {
	result := make(map[string]float64, len(m))
	for k, v := range m {
		switch n := v.(type) {
		case float64:
			result[strings.ToLower(k)] = n
		case float32:
			result[strings.ToLower(k)] = float64(n)
		case json.Number:
			if f, err := n.Float64(); err == nil {
				result[strings.ToLower(k)] = f
			}
		}
	}
	return result
}

// ListBoardPins returns pins from a specific board.
func (c *Client) ListBoardPins(ctx context.Context, accessToken, boardID string, pageSize int, bookmark string) (*model.PinterestPinsResponse, error) {
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}

	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}
	reqURL := c.apiBase + "/boards/" + url.PathEscape(boardID) + "/pins"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var pinsResp model.PinterestPinsResponse
	if err := json.Unmarshal(respBody, &pinsResp); err != nil {
		return nil, err
	}
	return &pinsResp, nil
}

// ListUserPins returns all pins owned by the authenticated user.
// Pinterest API: GET /v5/pins
func (c *Client) ListUserPins(ctx context.Context, accessToken string, pageSize int, bookmark string, creativeTypes []string) (*model.PinterestPinsResponse, error) {
	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}
	for _, ct := range creativeTypes {
		q.Add("creative_types", ct)
	}
	q.Set("pin_metrics", "true")

	reqURL := c.apiBase + "/pins"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var pinsResp model.PinterestPinsResponse
	if err := json.Unmarshal(respBody, &pinsResp); err != nil {
		return nil, err
	}
	return &pinsResp, nil
}

// SearchPins searches the user's own pins by query.
// Pinterest API: GET /v5/search/pins
func (c *Client) SearchPins(ctx context.Context, accessToken, query string, pageSize int, bookmark string) (*model.PinterestPinsResponse, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("pinterest: search query is required")
	}

	q := url.Values{}
	q.Set("query", query)
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}

	reqURL := c.apiBase + "/search/pins?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var pinsResp model.PinterestPinsResponse
	if err := json.Unmarshal(respBody, &pinsResp); err != nil {
		return nil, err
	}
	return &pinsResp, nil
}

// SearchBoards searches the user's own boards by query.
// Pinterest API: GET /v5/search/boards
func (c *Client) SearchBoards(ctx context.Context, accessToken, query string, pageSize int, bookmark string) (*model.PinterestBoardsResponse, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("pinterest: search query is required")
	}

	q := url.Values{}
	q.Set("query", query)
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}

	reqURL := c.apiBase + "/search/boards?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var boardsResp model.PinterestBoardsResponse
	if err := json.Unmarshal(respBody, &boardsResp); err != nil {
		return nil, err
	}
	return &boardsResp, nil
}

// SavePin saves (repins) a pin to a board or board section.
// Pinterest API: POST /v5/pins/{pin_id}/save
func (c *Client) SavePin(ctx context.Context, accessToken, pinID, boardID, boardSectionID string) (*model.PinterestPin, error) {
	if strings.TrimSpace(pinID) == "" {
		return nil, fmt.Errorf("pinterest: pin id is required")
	}
	if strings.TrimSpace(boardID) == "" {
		return nil, fmt.Errorf("pinterest: board id is required")
	}

	reqURL := c.apiBase + "/pins/" + url.PathEscape(pinID) + "/save"

	body := model.SavePinRequest{
		BoardID:        boardID,
		BoardSectionID: boardSectionID,
	}

	respBody, status, err := c.doJSON(ctx, http.MethodPost, reqURL, accessToken, body)
	if err != nil {
		return nil, err
	}
	if status < 200 || status >= 300 {
		return nil, apierror.Parse(status, respBody)
	}

	var pin model.PinterestPin
	if err := json.Unmarshal(respBody, &pin); err != nil {
		return nil, err
	}
	return &pin, nil
}

// GetSuggestedTerms returns autocomplete suggestions for a search term.
// Pinterest API: GET /v5/terms/suggested
func (c *Client) GetSuggestedTerms(ctx context.Context, accessToken, term string, limit int) ([]string, error) {
	if strings.TrimSpace(term) == "" {
		return nil, fmt.Errorf("pinterest: term is required")
	}

	q := url.Values{}
	q.Set("term", term)
	if limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", limit))
	}

	reqURL := c.apiBase + "/terms/suggested?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	// Pinterest returns an array of objects with a "term" field.
	var items []struct {
		Term string `json:"term"`
	}
	if err := json.Unmarshal(respBody, &items); err != nil {
		return nil, fmt.Errorf("pinterest: parse suggested terms: %w", err)
	}

	result := make([]string, 0, len(items))
	for _, item := range items {
		if item.Term != "" {
			result = append(result, item.Term)
		}
	}
	return result, nil
}

// GetTrendingKeywords returns trending keywords for a region and trend type.
// Pinterest API: GET /v5/trends/keywords/{region}/top/{trend_type}
func (c *Client) GetTrendingKeywords(ctx context.Context, accessToken string, params model.TrendingKeywordsParams) (*model.TrendingKeywordsResponse, error) {
	if strings.TrimSpace(params.Region) == "" {
		return nil, fmt.Errorf("pinterest: region is required")
	}
	if strings.TrimSpace(params.TrendType) == "" {
		return nil, fmt.Errorf("pinterest: trend type is required")
	}

	reqURL := c.apiBase + "/trends/keywords/" + url.PathEscape(params.Region) + "/top/" + url.PathEscape(params.TrendType)

	q := url.Values{}
	if len(params.Interests) > 0 {
		for _, interest := range params.Interests {
			q.Add("interests", interest)
		}
	}
	if params.Limit > 0 {
		q.Set("limit", fmt.Sprintf("%d", params.Limit))
	}
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.TrendingKeywordsResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("pinterest: parse trending keywords: %w", err)
	}
	return &resp, nil
}

// GetRelatedTerms returns terms logically related to input terms.
// Pinterest API: GET /v5/terms/related
func (c *Client) GetRelatedTerms(ctx context.Context, accessToken string, terms []string) (map[string][]string, error) {
	if len(terms) == 0 {
		return nil, fmt.Errorf("pinterest: at least one term is required")
	}

	q := url.Values{}
	for _, t := range terms {
		q.Add("terms", t)
	}

	reqURL := c.apiBase + "/terms/related?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp struct {
		RelatedTermsList []struct {
			Term         string   `json:"term"`
			RelatedTerms []string `json:"related_terms"`
		} `json:"related_terms_list"`
	}
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("pinterest: parse related terms: %w", err)
	}

	result := make(map[string][]string, len(resp.RelatedTermsList))
	for _, item := range resp.RelatedTermsList {
		result[item.Term] = item.RelatedTerms
	}
	return result, nil
}

func (c *Client) doJSON(ctx context.Context, method, reqURL, accessToken string, body any) ([]byte, int, error) {
	var r io.Reader
	if body != nil {
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		r = bytes.NewReader(bodyBytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, r)
	if err != nil {
		return nil, 0, err
	}
	if accessToken != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", accessToken))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	return respBody, resp.StatusCode, nil
}

// ListUserWebsites returns websites associated with the user account.
// Pinterest API: GET /v5/user_account/websites
func (c *Client) ListUserWebsites(ctx context.Context, accessToken string) ([]model.UserWebsiteSummary, error) {
	respBody, status, err := c.doJSON(ctx, http.MethodGet, c.apiBase+"/user_account/websites", accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.UserWebsitesResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// GetWebsiteVerification returns verification methods for claiming a website.
// Pinterest API: GET /v5/user_account/websites/verification
func (c *Client) GetWebsiteVerification(ctx context.Context, accessToken, website string) (*model.UserWebsiteVerification, error) {
	reqURL := c.apiBase + "/user_account/websites/verification?website=" + url.QueryEscape(website)

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.UserWebsiteVerification
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// ClaimWebsite claims/verifies a website for the user account.
// Pinterest API: POST /v5/user_account/websites
func (c *Client) ClaimWebsite(ctx context.Context, accessToken, website, verificationMethod string) (*model.UserWebsiteSummary, error) {
	body := model.ClaimWebsiteRequest{
		Website:            website,
		VerificationMethod: verificationMethod,
	}

	respBody, status, err := c.doJSON(ctx, http.MethodPost, c.apiBase+"/user_account/websites", accessToken, body)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.UserWebsiteSummary
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func (c *Client) doForm(ctx context.Context, reqURL, clientID, clientSecret string, form url.Values) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	authHeader := base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%s:%s", clientID, clientSecret))
	req.Header.Set("Authorization", fmt.Sprintf("Basic %s", authHeader))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	return respBody, resp.StatusCode, nil
}

func normalizeURLScheme(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") {
		return rawURL
	}
	return "https://" + rawURL
}

func multipartBodyForFile(params map[string]string, fileField, fileName string, file io.Reader, fileSize int64) (io.Reader, string, int64, error) {
	headerBuf := &bytes.Buffer{}
	mw := multipart.NewWriter(headerBuf)
	for k, v := range params {
		if err := mw.WriteField(k, v); err != nil {
			mw.Close()
			return nil, "", 0, err
		}
	}
	if _, err := mw.CreateFormFile(fileField, fileName); err != nil {
		mw.Close()
		return nil, "", 0, err
	}
	headerLen := headerBuf.Len()
	if err := mw.Close(); err != nil {
		return nil, "", 0, err
	}

	headerBytes := headerBuf.Bytes()
	footer := headerBytes[headerLen:]
	header := headerBytes[:headerLen]

	totalLen := int64(len(header)) + fileSize + int64(len(footer))
	bodyReader := io.MultiReader(bytes.NewReader(header), file, bytes.NewReader(footer))

	return bodyReader, mw.FormDataContentType(), totalLen, nil
}

// GetFeaturedTopics returns featured trending topics.
// Pinterest API: GET /v5/trends/topics/featured
func (c *Client) GetFeaturedTopics(ctx context.Context, accessToken string, region string, interest string) ([]model.FeaturedTopic, error) {
	if strings.TrimSpace(region) == "" {
		return nil, fmt.Errorf("pinterest: region is required")
	}

	q := url.Values{}
	q.Set("region", region)
	if interest != "" {
		q.Set("interest", interest)
	}

	reqURL := c.apiBase + "/trends/topics/featured?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp []model.FeaturedTopic
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("pinterest: parse featured topics: %w", err)
	}
	return resp, nil
}

// GetTrendingProductCategories returns trending product categories.
// Pinterest API: GET /v5/trends/product_categories/trending
func (c *Client) GetTrendingProductCategories(ctx context.Context, accessToken string, region string, verticals []string) ([]model.TrendingProductCategory, error) {
	if strings.TrimSpace(region) == "" {
		return nil, fmt.Errorf("pinterest: region is required")
	}

	q := url.Values{}
	q.Set("region", region)
	for _, v := range verticals {
		q.Add("verticals", v)
	}

	reqURL := c.apiBase + "/trends/product_categories/trending?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp []model.TrendingProductCategory
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("pinterest: parse trending product categories: %w", err)
	}
	return resp, nil
}

// GetProductCategoryDetails returns details for specific product categories.
// Pinterest API: GET /v5/trends/product_categories/details
func (c *Client) GetProductCategoryDetails(ctx context.Context, accessToken string, region string, categories []string) ([]model.ProductCategoryDetail, error) {
	if strings.TrimSpace(region) == "" {
		return nil, fmt.Errorf("pinterest: region is required")
	}
	if len(categories) == 0 {
		return nil, fmt.Errorf("pinterest: at least one category is required")
	}
	if len(categories) > 20 {
		return nil, fmt.Errorf("pinterest: max 20 categories allowed")
	}

	q := url.Values{}
	q.Set("region", region)
	for _, cat := range categories {
		q.Add("product_categories", cat)
	}

	reqURL := c.apiBase + "/trends/product_categories/details?" + q.Encode()

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp []model.ProductCategoryDetail
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("pinterest: parse product category details: %w", err)
	}
	return resp, nil
}

// ListFollowers returns followers of the authenticated user.
// Pinterest API: GET /v5/user_account/followers
func (c *Client) ListFollowers(ctx context.Context, accessToken string, pageSize int, bookmark string) (*model.PinterestUsersResponse, error) {
	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}
	reqURL := c.apiBase + "/user_account/followers"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.PinterestUsersResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("pinterest: parse followers: %w", err)
	}
	return &resp, nil
}

// ListFollowingBoards returns boards the authenticated user follows.
// Pinterest API: GET /v5/user_account/following/boards
func (c *Client) ListFollowingBoards(ctx context.Context, accessToken string, pageSize int, bookmark string) (*model.PinterestBoardsResponse, error) {
	q := url.Values{}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprintf("%d", pageSize))
	}
	if strings.TrimSpace(bookmark) != "" {
		q.Set("bookmark", bookmark)
	}
	reqURL := c.apiBase + "/user_account/following/boards"
	if len(q) > 0 {
		reqURL += "?" + q.Encode()
	}

	respBody, status, err := c.doJSON(ctx, http.MethodGet, reqURL, accessToken, nil)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, apierror.Parse(status, respBody)
	}

	var resp model.PinterestBoardsResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("pinterest: parse following boards: %w", err)
	}
	return &resp, nil
}
