package model

import "time"

const (
	OnboardingStatusPending   = "pending"
	OnboardingStatusAnalyzing = "analyzing"
	OnboardingStatusCompleted = "completed"
	OnboardingStatusFailed    = "failed"
)

const (
	OnboardingMiniStatusNewUser      = "new_user"
	OnboardingMiniStatusHasAccount   = "has_account"
	OnboardingMiniStatusHasCampaigns = "has_campaigns"
	OnboardingMiniStatusCompleted    = "completed"
)

// Composite onboarding analysis statuses.
const (
	OnboardingCompositeStatusRunning          = "running"
	OnboardingCompositeStatusCompleted        = "completed"
	OnboardingCompositeStatusCompletedPartial = "completed_partial"
	OnboardingCompositeStatusFailed           = "failed"
)

// Onboarding analysis types for parallel analyses.
const (
	AIAnalysisTypeOnboardingTrends       AIAnalysisType = "onboarding_trends"
	AIAnalysisTypeOnboardingStats        AIAnalysisType = "onboarding_stats"
	AIAnalysisTypeOnboardingSEO          AIAnalysisType = "onboarding_seo"
	AIAnalysisTypeOnboardingContent      AIAnalysisType = "onboarding_content"
	AIAnalysisTypeOnboardingCompetitor   AIAnalysisType = "onboarding_competitor"
	AIAnalysisTypeOnboardingAudience     AIAnalysisType = "onboarding_audience"
	AIAnalysisTypeOnboardingCampaignPlan AIAnalysisType = "onboarding_campaign_plan"

	// AIAnalysisTypeOnboardingCritique is the 8-th agent — the critic.
	// Unlike the other seven, it does not run in parallel: it consumes their
	// outputs after g.Wait() and synthesises a coherent plan, flagging
	// contradictions between agents.  This upgrades the pipeline from pure
	// fan-out/aggregate into a proper multi-agent collaboration pattern.
	AIAnalysisTypeOnboardingCritique AIAnalysisType = "onboarding_critique"
)

// OnboardingAnalysis represents the AI analysis result for a Pinterest account.
type OnboardingAnalysis struct {
	ID                 int64     `db:"id"`
	UserTgID           int64     `db:"user_tg_id"`
	PinterestAccountID int64     `db:"pinterest_account_id"`
	AnalysisText       string    `db:"analysis_text"`
	DemoPinPrompt      *string   `db:"demo_pin_prompt"`
	DemoPinTaskID      *string   `db:"demo_pin_task_id"`
	DemoPinImageURL    *string   `db:"demo_pin_image_url"`
	DemoPinPublished   bool      `db:"demo_pin_published"`
	DemoPinID          *string   `db:"demo_pin_id"`
	Status             string    `db:"status"`
	CreatedAt          time.Time `db:"created_at"`
	UpdatedAt          time.Time `db:"updated_at"`
}

// OnboardingCompositeAnalysis represents the parent analysis with 7 parallel sub-analyses.
type OnboardingCompositeAnalysis struct {
	ID                     int64      `db:"id"`
	UserTgID               int64      `db:"user_tg_id"`
	PinterestAccountID     int64      `db:"pinterest_account_id"`
	DetectedNiche          *string    `db:"detected_niche"`
	TrendsAnalysisID       *int64     `db:"trends_analysis_id"`
	StatsAnalysisID        *int64     `db:"stats_analysis_id"`
	SEOAnalysisID          *int64     `db:"seo_analysis_id"`
	ContentAnalysisID      *int64     `db:"content_analysis_id"`
	CompetitorAnalysisID   *int64     `db:"competitor_analysis_id"`
	AudienceAnalysisID     *int64     `db:"audience_analysis_id"`
	CampaignPlanAnalysisID *int64     `db:"campaign_plan_analysis_id"`
	CritiqueAnalysisID     *int64     `db:"critique_analysis_id"`
	Status                 string     `db:"status"`
	CompletedCount         int        `db:"completed_count"`
	TotalCount             int        `db:"total_count"`
	DemoPinPrompt          *string    `db:"demo_pin_prompt"`
	CreatedAt              time.Time  `db:"created_at"`
	CompletedAt            *time.Time `db:"completed_at"`
}

// OnboardingTrendsResult represents trends analysis result.
type OnboardingTrendsResult struct {
	CurrentTrends   []TrendTopic `json:"current_trends"`
	MatchingTrends  []string     `json:"matching_trends"`
	TrendKeywords   []string     `json:"trend_keywords"`
	Recommendations []string     `json:"recommendations"`
	Summary         string       `json:"summary"`
}

// OnboardingStatsResult represents account statistics analysis result.
type OnboardingStatsResult struct {
	OverallScore       int      `json:"overall_score"`
	EngagementRate     string   `json:"engagement_rate"`
	GrowthTrend        string   `json:"growth_trend"`
	WeakMetrics        []string `json:"weak_metrics"`
	StrongMetrics      []string `json:"strong_metrics"`
	ImprovementActions []string `json:"improvement_actions"`
	Summary            string   `json:"summary"`
}

// OnboardingSEOResult represents SEO analysis result.
type OnboardingSEOResult struct {
	TitleScore       int      `json:"title_score"`
	DescriptionScore int      `json:"description_score"`
	KeywordGaps      []string `json:"keyword_gaps"`
	OptimalKeywords  []string `json:"optimal_keywords"`
	TitleTemplates   []string `json:"title_templates"`
	DescTemplates    []string `json:"desc_templates"`
	Summary          string   `json:"summary"`
}

// OnboardingContentResult represents content strategy analysis result.
type OnboardingContentResult struct {
	ContentTypes     []string `json:"content_types"`
	ViralPatterns    []string `json:"viral_patterns"`
	ContentCalendar  []string `json:"content_calendar"`
	ImageStyles      []string `json:"image_styles"`
	PostingFrequency string   `json:"posting_frequency"`
	DemoPinPrompt    string   `json:"demo_pin_prompt"`
	Summary          string   `json:"summary"`
}

// Competitor represents a competitor in analysis.
type Competitor struct {
	Name        string `json:"name"`
	Followers   string `json:"followers"`
	Description string `json:"description"`
}

// OnboardingCompetitorResult represents competitor analysis result.
type OnboardingCompetitorResult struct {
	TopCompetitors      []Competitor `json:"top_competitors"`
	CompetitorGaps      []string     `json:"competitor_gaps"`
	WinningStrategies   []string     `json:"winning_strategies"`
	DifferentiationTips []string     `json:"differentiation_tips"`
	Summary             string       `json:"summary"`
}

// OnboardingAudienceResult represents audience analysis result.
type OnboardingAudienceResult struct {
	PrimaryAudience    AudienceProfile  `json:"primary_audience"`
	AudienceBehavior   AudienceBehavior `json:"audience_behavior"`
	AudiencePainPoints []string         `json:"audience_pain_points"`
	ContentTriggers    []string         `json:"content_triggers"`
	Recommendations    []string         `json:"recommendations"`
	Summary            string           `json:"summary"`
}

// AudienceProfile represents demographic profile.
type AudienceProfile struct {
	AgeRange    string   `json:"age_range"`
	GenderSplit string   `json:"gender_split"`
	Locations   []string `json:"locations"`
	Interests   []string `json:"interests"`
}

// AudienceBehavior represents behavioral patterns.
type AudienceBehavior struct {
	PeakActivityTimes     []string `json:"peak_activity_times"`
	PreferredContentTypes []string `json:"preferred_content_types"`
	EngagementPatterns    []string `json:"engagement_patterns"`
}

// CampaignPlanResult represents campaign plan analysis result.
type CampaignPlanResult struct {
	RecommendedCampaigns []RecommendedCampaign `json:"recommended_campaigns"`
	GeneralTips          []string              `json:"general_tips"`
	Summary              string                `json:"summary"`
}

// RecommendedCampaign represents a recommended campaign configuration.
type RecommendedCampaign struct {
	Name              string              `json:"name"`
	Description       string              `json:"description"`
	Provider          string              `json:"provider"`
	ProviderReason    string              `json:"provider_reason"`
	ProviderConfig    CampaignProviderCfg `json:"provider_config"`
	PromptTemplate    string              `json:"prompt_template"`
	PromptRules       string              `json:"prompt_rules"`
	ImagesNeeded      bool                `json:"images_needed"`
	ImagesDescription string              `json:"images_description"`
	TitleConfig       CampaignTitleConfig `json:"title_config"`
	DescriptionConfig CampaignDescConfig  `json:"description_config"`
	PinTextStyle      string              `json:"pin_text_style"`
	BoardRecommend    string              `json:"board_recommendation"`
	Schedule          CampaignScheduleCfg `json:"schedule"`
	RequireApproval   bool                `json:"require_approval"`
	ApprovalReason    string              `json:"approval_reason"`
	UseCarousel       bool                `json:"use_carousel"`
	CarouselReason    string              `json:"carousel_reason,omitempty"`
}

// CampaignProviderCfg represents provider-specific configuration.
type CampaignProviderCfg struct {
	Model       string `json:"model,omitempty"`
	AspectRatio string `json:"aspect_ratio,omitempty"`
	Quality     string `json:"quality,omitempty"`
	Version     string `json:"version,omitempty"`
	Duration    string `json:"duration,omitempty"`
}

// CampaignTitleConfig represents title generation configuration.
type CampaignTitleConfig struct {
	GenerateEachPin bool     `json:"generate_each_pin"`
	StaticTitle     *string  `json:"static_title,omitempty"`
	TitleStyle      string   `json:"title_style,omitempty"`
	TitleExamples   []string `json:"title_examples,omitempty"`
}

// CampaignDescConfig represents description generation configuration.
type CampaignDescConfig struct {
	GenerateEachPin   bool     `json:"generate_each_pin"`
	StaticDescription *string  `json:"static_description,omitempty"`
	DescriptionStyle  string   `json:"description_style,omitempty"`
	DescExamples      []string `json:"description_examples,omitempty"`
}

// CampaignScheduleCfg represents schedule configuration.
type CampaignScheduleCfg struct {
	DailyPins       int    `json:"daily_pins"`
	WindowStart     string `json:"window_start,omitempty"`
	WindowEnd       string `json:"window_end,omitempty"`
	PrimaryCountry  string `json:"primary_country,omitempty"`
	PrimaryLanguage string `json:"primary_language,omitempty"`
	Reason          string `json:"reason"`
}

// OnboardingCritiqueInput is the bundle of raw JSONs produced by the seven
// parallel agents.  The critic receives it after g.Wait() and produces a
// coherent synthesis; fields are raw strings (not parsed structs) to keep
// the critic tolerant to partial failures — if an agent crashed, its field
// is empty and the critic is instructed to mention the gap.
type OnboardingCritiqueInput struct {
	DetectedNiche    string
	TrendsJSON       string
	StatsJSON        string
	SEOJSON          string
	ContentJSON      string
	CompetitorJSON   string
	AudienceJSON     string
	CampaignPlanJSON string
}

// OnboardingCritiqueResult is the 8-th agent's output: a synthesis that
// cross-checks the seven parallel agents and highlights contradictions,
// alignments and a ranked action list.
type OnboardingCritiqueResult struct {
	Contradictions  []string `json:"contradictions"`
	Alignments      []string `json:"alignments"`
	PriorityActions []string `json:"priority_actions"`
	ConfidenceScore int      `json:"confidence_score"`
	SynthesizedPlan string   `json:"synthesized_plan"`
	Summary         string   `json:"summary"`
}

type OnboardingMiniAppResult struct {
	Status              string
	AnalysisStatus      string
	CompletedCount      int
	TotalCount          int
	DetectedNiche       *string
	DemoPinPrompt       *string
	DemoPinImageURL     *string
	RecommendedPlans    []RecommendedCampaign
	ContentSummary      *string
	CampaignPlanSummary *string
}
