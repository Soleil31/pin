package model

import (
	"encoding/json"
	"time"
)

type PinterestToken struct {
	ID           int64     `db:"id"`
	UserID       int64     `db:"user_tg_id"`
	AccessToken  string    `db:"access_token"`
	RefreshToken string    `db:"refresh_token"`
	ExpiresAt    time.Time `db:"expires_at"`
	Scope        string    `db:"scope"`
	TokenType    string    `db:"token_type"`
}

type PinterestTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
	TokenType    string `json:"token_type"`
}

type PinterestCreatePinRequest struct {
	BoardID        string               `json:"board_id"`
	BoardSectionID string               `json:"board_section_id,omitempty"`
	Title          string               `json:"title,omitempty"`
	Link           string               `json:"link,omitempty"`
	AltText        string               `json:"alt_text,omitempty"`
	Description    string               `json:"description,omitempty"`
	DominantColor  string               `json:"dominant_color,omitempty"`
	MediaSource    PinterestMediaSource `json:"media_source"`
	PublishAt      *string              `json:"publish_at,omitempty"`
}

type PinterestMediaSource struct {
	SourceType    string `json:"source_type"`
	URL           string `json:"url,omitempty"`
	MediaID       string `json:"media_id,omitempty"`
	CoverImageURL string `json:"cover_image_url,omitempty"`
}

type PinterestCreatePinResponse struct {
	ID   string `json:"id"`
	Link string `json:"link"`
	URL  string `json:"url"`
}

type CreatePinterestPinRecordReq struct {
	UserID         int64
	Bot            string
	PinID          string
	PinURL         string
	BoardID        string
	BoardSectionID *string
	TaskID         *string
	ImageNumber    *int
	ContentType    string
	Title          *string
	Description    *string
	DominantColor  *string
}

type PinterestBoard struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Privacy     *string `json:"privacy,omitempty"`
	PinCount    *int    `json:"pin_count,omitempty"`
}

type UpdateBoardRequest struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
}

type PinterestBoardsResponse struct {
	Items    []PinterestBoard `json:"items"`
	Bookmark *string          `json:"bookmark"`
}

type PinterestBoardSection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PinterestBoardSectionsResponse struct {
	Items    []PinterestBoardSection `json:"items"`
	Bookmark *string                 `json:"bookmark"`
}

type PinterestRegisterMediaResponse struct {
	ID           string            `json:"id"`
	MediaID      string            `json:"media_id"`
	MediaType    string            `json:"media_type"`
	Status       string            `json:"status"`
	UploadURL    string            `json:"upload_url"`
	UploadParams map[string]string `json:"upload_parameters"`
}

type PinterestMediaStatusResponse struct {
	ID        string `json:"media_id"`
	MediaType string `json:"media_type"`
	Status    string `json:"status"`
}

type PinterestMedia struct {
	MediaID   string `json:"media_id"`
	MediaType string `json:"media_type"`
	Status    string `json:"status"`
}

type PinterestMediaListResponse struct {
	Items    []PinterestMedia `json:"items"`
	Bookmark *string          `json:"bookmark"`
}

// PinterestUserAccount represents the user account information.
type PinterestUserAccount struct {
	Username       string `json:"username"`
	AccountType    string `json:"account_type"`
	ProfileImage   string `json:"profile_image"`
	WebsiteURL     string `json:"website_url"`
	BoardCount     int    `json:"board_count"`
	PinCount       int    `json:"pin_count"`
	FollowerCount  int    `json:"follower_count"`
	FollowingCount int    `json:"following_count"`
}

// PinterestPin represents a pin with full details.
type PinterestPin struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Description   string         `json:"description"`
	Link          string         `json:"link"`
	BoardID       string         `json:"board_id,omitempty"`
	BoardOwner    *PinBoardOwner `json:"board_owner,omitempty"`
	Media         *PinMedia      `json:"media,omitempty"`
	CreatedAt     string         `json:"created_at,omitempty"`
	DominantColor string         `json:"dominant_color,omitempty"`
	AltText       string         `json:"alt_text,omitempty"`
	CreativeType  string         `json:"creative_type,omitempty"`
}

// SavePinRequest represents a request to save (repin) a pin to a board.
type SavePinRequest struct {
	BoardID        string `json:"board_id"`
	BoardSectionID string `json:"board_section_id,omitempty"`
}

// PinBoardOwner represents the owner of the board.
type PinBoardOwner struct {
	Username string `json:"username"`
}

// PinMedia represents media information for a pin.
type PinMedia struct {
	MediaType string    `json:"media_type"`
	Images    *PinImage `json:"images,omitempty"`
}

// PinImage represents image data for a pin.
type PinImage struct {
	Original *PinImageSize `json:"originals,omitempty"`
	Size600  *PinImageSize `json:"600x,omitempty"`
	Size400  *PinImageSize `json:"400x300,omitempty"`
	Size150  *PinImageSize `json:"150x150,omitempty"`
}

// PinImageSize represents a specific image size.
type PinImageSize struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// PinterestPinsResponse represents a paginated list of pins.
type PinterestPinsResponse struct {
	Items    []PinterestPin `json:"items"`
	Bookmark *string        `json:"bookmark"`
}

// UpdatePinRequest represents a request to update a pin.
type UpdatePinRequest struct {
	BoardID        *string `json:"board_id,omitempty"`
	BoardSectionID *string `json:"board_section_id,omitempty"`
	Title          *string `json:"title,omitempty"`
	Description    *string `json:"description,omitempty"`
	Link           *string `json:"link,omitempty"`
	AltText        *string `json:"alt_text,omitempty"`
}

// CreateBoardRequest represents a request to create a new board.
type CreateBoardRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	Privacy     *string `json:"privacy,omitempty"` // PUBLIC or SECRET
}

// CarouselItem represents a single image in a carousel pin.
type CarouselItem struct {
	URL         string `json:"url"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Link        string `json:"link,omitempty"`
}

// PinterestCarouselMediaSource represents a media source for carousel pins with multiple images.
type PinterestCarouselMediaSource struct {
	SourceType string         `json:"source_type"`
	Items      []CarouselItem `json:"items"`
}

// PinterestCreateCarouselPinRequest represents a request to create a carousel pin.
type PinterestCreateCarouselPinRequest struct {
	BoardID        string                       `json:"board_id"`
	BoardSectionID string                       `json:"board_section_id,omitempty"`
	Title          string                       `json:"title,omitempty"`
	Description    string                       `json:"description,omitempty"`
	Link           string                       `json:"link,omitempty"`
	AltText        string                       `json:"alt_text,omitempty"`
	MediaSource    PinterestCarouselMediaSource `json:"media_source"`
	PublishAt      *string                      `json:"publish_at,omitempty"`
}

// TrendingKeywordsParams contains parameters for the trending keywords API call.
type TrendingKeywordsParams struct {
	Region    string   // required: US, CA, DE, FR, ES, IT, GB+IE, BR, MX, AU+NZ, etc.
	TrendType string   // required: growing, monthly, yearly, seasonal
	Interests []string // optional: animals, art, beauty, design, food_and_drinks, home_decor, etc.
	Limit     int      // optional: max 50
}

// TrendingKeywordsResponse represents the response from Pinterest Trends API.
type TrendingKeywordsResponse struct {
	Trends []TrendingKeyword `json:"trends"`
}

// TrendingKeyword represents a single trending keyword with growth metrics.
type TrendingKeyword struct {
	Keyword      string             `json:"keyword"`
	PctGrowthWoW float64            `json:"pct_growth_wow"`
	PctGrowthMoM float64            `json:"pct_growth_mom"`
	PctGrowthYoY float64            `json:"pct_growth_yoy"`
	TimeSeries   map[string]float64 `json:"time_series"`
}

// PinterestUserSummary represents a summary of a Pinterest user (e.g. follower).
// Per OpenAPI 5.23.0, UserSummary only contains "type" and "username".
type PinterestUserSummary struct {
	Type     string `json:"type,omitempty"`
	Username string `json:"username"`
}

// PinterestUsersResponse represents a paginated list of Pinterest users.
type PinterestUsersResponse struct {
	Items    []PinterestUserSummary `json:"items"`
	Bookmark *string                `json:"bookmark"`
}

// TopPinAnalytics represents a top performing pin with its metrics.
type TopPinAnalytics struct {
	PinID      string             `json:"pin_id"`
	Metrics    map[string]float64 `json:"metrics"`
	DataStatus json.RawMessage    `json:"data_status,omitempty"`
}

// TopPinsResponse represents a response from the top pins analytics endpoint.
type TopPinsResponse struct {
	Pins      []TopPinAnalytics `json:"pins"`
	SortBy    string            `json:"sort_by"`
	StartDate string            `json:"start_date"`
	EndDate   string            `json:"end_date"`
}

// UserWebsiteSummary represents a website associated with a Pinterest user account.
type UserWebsiteSummary struct {
	Website    string  `json:"website"`
	Status     string  `json:"status"`
	VerifiedAt *string `json:"verified_at,omitempty"`
}

// UserWebsitesResponse represents a paginated list of user websites.
type UserWebsitesResponse struct {
	Items    []UserWebsiteSummary `json:"items"`
	Bookmark *string              `json:"bookmark,omitempty"`
}

// UserWebsiteVerification contains verification methods for claiming a website.
type UserWebsiteVerification struct {
	DNSTxtRecord     string `json:"dns_txt_record"`
	Filename         string `json:"filename"`
	FileContent      string `json:"file_content"`
	Metatag          string `json:"metatag"`
	VerificationCode string `json:"verification_code"`
}

// ClaimWebsiteRequest represents a request to claim/verify a website.
type ClaimWebsiteRequest struct {
	Website            string `json:"website"`
	VerificationMethod string `json:"verification_method"`
}

// FeaturedTopic represents a featured trending topic from Pinterest.
type FeaturedTopic struct {
	Topic       string `json:"topic"`
	Description string `json:"description,omitempty"`
	ImageURL    string `json:"image_url,omitempty"`
}

// TrendingProductCategory represents a trending product category.
type TrendingProductCategory struct {
	EngagementType     string   `json:"engagement_type"`
	PctChangeMoM       float64  `json:"pct_change_mom"`
	PercentRelativeVol float64  `json:"percent_relative_volume"`
	ProductCategory    string   `json:"product_category"`
	Verticals          []string `json:"verticals"`
}

// ProductCategoryDetail represents detailed trends data for a product category.
type ProductCategoryDetail struct {
	ProductCategory string             `json:"product_category"`
	HasPrediction   bool               `json:"has_prediction"`
	RelatedSearches []string           `json:"related_searches"`
	TimeSeries      map[string]float64 `json:"time_series"`
}
