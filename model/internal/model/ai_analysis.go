package model

import "time"

// AI Analysis types
type AIAnalysisType string

const (
	AIAnalysisTypeAccount         AIAnalysisType = "account"
	AIAnalysisTypePinterestTrends AIAnalysisType = "pinterest_trends"
)

// AI Analysis statuses
const (
	AIAnalysisStatusPending   = "pending"
	AIAnalysisStatusRunning   = "running"
	AIAnalysisStatusCompleted = "completed"
	AIAnalysisStatusFailed    = "failed"
)

// AIAnalysis represents an AI analysis record in the database.
type AIAnalysis struct {
	ID                 int64          `db:"id"`
	UserTgID           int64          `db:"user_tg_id"`
	PinterestAccountID *int64         `db:"pinterest_account_id"`
	AnalysisType       AIAnalysisType `db:"analysis_type"`
	InputData          *string        `db:"input_data"`
	ResultText         *string        `db:"result_text"`
	ResultJSON         *string        `db:"result_json"`
	Status             string         `db:"status"`
	ErrorMessage       *string        `db:"error_message"`
	CreatedAt          time.Time      `db:"created_at"`
	CompletedAt        *time.Time     `db:"completed_at"`
}

// AccountAnalysisResult represents structured account analysis result.
type AccountAnalysisResult struct {
	Score              int      `json:"score"`
	Strengths          []string `json:"strengths"`
	Weaknesses         []string `json:"weaknesses"`
	Recommendations    []string `json:"recommendations"`
	TopBoards          []string `json:"top_boards"`
	OptimalPostingTime string   `json:"optimal_posting_time,omitempty"`
	PrimaryCountry     string   `json:"primary_country,omitempty"`
	PrimaryLanguage    string   `json:"primary_language,omitempty"`
	Summary            string   `json:"summary"`
}

// TrendTopic represents a trending topic.
type TrendTopic struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Growth      string `json:"growth"`
}

// PinterestTrendsResult represents Pinterest trends analysis result.
type PinterestTrendsResult struct {
	TrendingTopics  []TrendTopic `json:"trending_topics"`
	RecommendedTags []string     `json:"recommended_tags"`
	ContentIdeas    []string     `json:"content_ideas"`
	TrendForecast   []string     `json:"trend_forecast"`
	Summary         string       `json:"summary"`
}

