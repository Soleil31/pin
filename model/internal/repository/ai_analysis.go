package repository

import (
	"context"
	"fmt"
	"time"

	"thesis/internal/model"
)

// CreateAIAnalysis inserts a new users.ai_analysis row, populating a.ID on return.
// One such record is created per parallel agent (7 per composite onboarding run).
func (r *repository) CreateAIAnalysis(ctx context.Context, a *model.AIAnalysis) error {
	now := time.Now().UTC()

	const query = `
		insert into users.ai_analysis
			(user_tg_id, pinterest_account_id, analysis_type, status, created_at)
		values ($1, $2, $3, $4, $5)
		returning id, created_at
	`
	row := r.db.QueryRow(ctx, query, a.UserTgID, a.PinterestAccountID, a.AnalysisType, a.Status, now)
	return row.Scan(&a.ID, &a.CreatedAt)
}

// UpdateAIAnalysisStatus flips an analysis to the given status and, if completed, stamps completed_at.
func (r *repository) UpdateAIAnalysisStatus(ctx context.Context, id int64, status string, errMsg *string) error {
	now := time.Now().UTC()

	const query = `
		update users.ai_analysis
		set status = $2,
		    error_message = $3,
		    completed_at = case when $2 in ('completed', 'failed') then $4 else completed_at end
		where id = $1
	`
	_, err := r.db.Exec(ctx, query, id, status, errMsg, now)
	return err
}

// UpdateAIAnalysisResult stores both the raw LLM text and the normalised JSON payload,
// and marks the analysis as completed.
func (r *repository) UpdateAIAnalysisResult(ctx context.Context, id int64, rawJSON, resultJSON string) error {
	now := time.Now().UTC()

	const query = `
		update users.ai_analysis
		set result_text = $2,
		    result_json = $3::jsonb,
		    status = 'completed',
		    completed_at = $4
		where id = $1
	`
	_, err := r.db.Exec(ctx, query, id, rawJSON, resultJSON, now)
	return err
}

// CreateOnboardingComposite is the parent row that references the 7 child analyses.
func (r *repository) CreateOnboardingComposite(ctx context.Context, c *model.OnboardingCompositeAnalysis) error {
	now := time.Now().UTC()

	const query = `
		insert into users.onboarding_composite_analysis
			(user_tg_id, pinterest_account_id, detected_niche, status, completed_count, total_count, created_at)
		values ($1, $2, $3, $4, 0, $5, $6)
		returning id, created_at
	`
	row := r.db.QueryRow(ctx, query, c.UserTgID, c.PinterestAccountID, c.DetectedNiche, c.Status, c.TotalCount, now)
	return row.Scan(&c.ID, &c.CreatedAt)
}

// UpdateOnboardingCompositeField is how children write back their IDs into the parent.
// Validates field name against a whitelist to avoid SQL injection.
func (r *repository) UpdateOnboardingCompositeField(ctx context.Context, id int64, field string, value int64) error {
	allowed := map[string]bool{
		"trends_analysis_id":        true,
		"stats_analysis_id":         true,
		"seo_analysis_id":           true,
		"content_analysis_id":       true,
		"competitor_analysis_id":    true,
		"audience_analysis_id":      true,
		"campaign_plan_analysis_id": true,
		"critique_analysis_id":      true,
	}
	if !allowed[field] {
		return fmt.Errorf("repository: field %q is not whitelisted", field)
	}

	query := fmt.Sprintf(`
		update users.onboarding_composite_analysis
		set %s = $2, completed_count = completed_count + 1
		where id = $1
	`, field)
	_, err := r.db.Exec(ctx, query, id, value)
	return err
}

// SetOnboardingCompositeStatus transitions the composite run to a terminal state.
func (r *repository) SetOnboardingCompositeStatus(ctx context.Context, id int64, status string, completedAt *time.Time) error {
	const query = `
		update users.onboarding_composite_analysis
		set status = $2, completed_at = $3
		where id = $1
	`
	_, err := r.db.Exec(ctx, query, id, status, completedAt)
	return err
}
