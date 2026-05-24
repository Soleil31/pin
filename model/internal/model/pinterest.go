package model

import "time"

// Pinterest API v5 endpoints used by the slim thesis bot.
const (
	PinterestAuthURL        = "https://www.pinterest.com/oauth/"
	PinterestTokenURL       = "https://api.pinterest.com/v5/oauth/token"
	PinterestPinsURL        = "https://api.pinterest.com/v5/pins"
	PinterestBoardsURL      = "https://api.pinterest.com/v5/boards"
	PinterestUserAccountURL = "https://api.pinterest.com/v5/user_account"

	PinterestMediaSourceTypeImageURL = "image_url"
)

// PinterestAccount is the Pinterest account linked to a Telegram user.
type PinterestAccount struct {
	ID              int64     `db:"id"`
	UserID          int64     `db:"user_tg_id"`
	PinterestUserID string    `db:"pinterest_user_id"`
	Username        *string   `db:"username"`
	CreatedAt       time.Time `db:"created_at"`
	UpdatedAt       time.Time `db:"updated_at"`
}

// PinterestToken stores the OAuth 2.0 tokens for a Pinterest account.
type PinterestToken struct {
	ID           int64     `db:"id"`
	AccountID    int64     `db:"pinterest_account_id"`
	AccessToken  string    `db:"access_token"`
	RefreshToken string    `db:"refresh_token"`
	ExpiresAt    time.Time `db:"expires_at"`
	Scope        string    `db:"scope"`
	TokenType    string    `db:"token_type"`
}

// PinterestTokenResponse is the JSON body returned by Pinterest /oauth/token.
type PinterestTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

// PinterestUserAccountResponse is the JSON body returned by /user_account.
type PinterestUserAccountResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
}

// PinterestBoard is a single board entry returned by /boards.
type PinterestBoard struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PinterestBoardsResponse is the paginated /boards response.
type PinterestBoardsResponse struct {
	Items []PinterestBoard `json:"items"`
}

// PinterestMediaSource is the media block of a Create Pin request.
type PinterestMediaSource struct {
	SourceType string `json:"source_type"`
	URL        string `json:"url,omitempty"`
}

// PinterestCreatePinRequest is the body of POST /pins.
type PinterestCreatePinRequest struct {
	BoardID     string               `json:"board_id"`
	Title       string               `json:"title,omitempty"`
	Description string               `json:"description,omitempty"`
	Link        string               `json:"link,omitempty"`
	MediaSource PinterestMediaSource `json:"media_source"`
}

// PinterestCreatePinResponse is the JSON returned by POST /pins.
type PinterestCreatePinResponse struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}
