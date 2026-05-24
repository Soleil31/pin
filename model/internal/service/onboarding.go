package service

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"thesis/internal/model"
	"thesis/pkg/gemini"
)

// OnboardingResult bundles the composite row with per-agent outcomes.
type OnboardingResult struct {
	CompositeID    int64
	CompletedCount int
	TotalCount     int
	DurationMs     int64
	PerAgent       map[string]AgentOutcome
}

// AgentOutcome is a single row in OnboardingResult.PerAgent.
type AgentOutcome struct {
	AnalysisID int64
	DurationMs int64
	Error      string
}

// RunOnboardingAnalyses implements the parallel orchestration that is the
// centrepiece of thesis 2.1.2.  Seven independent analyses are launched as
// goroutines through golang.org/x/sync/errgroup; aggregation is centralised
// in a single mutex-protected struct.
//
// Rationale for the choice (from the thesis): analyses are embarrassingly
// parallel (no data dependencies), I/O-bound (Gemini API latency dominates),
// and the fan-out pattern with centralised aggregation turns the overall
// latency from O(n) serial time into O(max_i) — close to constant.
func (s *service) RunOnboardingAnalyses(ctx context.Context, userID, accountID int64) (*OnboardingResult, error) {
	start := time.Now()

	// Mock account context.  The prod bot reads it from the real Pinterest API,
	// but for thesis demonstrations it is enough to feed the agents a fixed
	// example — what matters is that *seven Gemini calls run concurrently*.
	acctCtx := gemini.OnboardingAccountContext{
		Username:       "thesis_demo",
		AccountType:    "business",
		BoardCount:     4,
		PinCount:       42,
		FollowerCount:  150,
		FollowingCount: 60,
		BoardNames:     []string{"Home Decor", "DIY", "Minimal Interiors", "Lighting"},
		DetectedNiche:  "home decor",
	}

	composite := &model.OnboardingCompositeAnalysis{
		UserTgID:           userID,
		PinterestAccountID: accountID,
		Status:             model.OnboardingCompositeStatusRunning,
		TotalCount:         7,
	}
	if err := s.repo.CreateOnboardingComposite(ctx, composite); err != nil {
		return nil, err
	}

	result := &OnboardingResult{
		CompositeID: composite.ID,
		TotalCount:  7,
		PerAgent:    make(map[string]AgentOutcome, 7),
	}

	// rawByType accumulates the raw JSON output of every parallel agent
	// under mutex.  After g.Wait() the critic reads this map as its input —
	// no extra DB round-trip needed.
	rawByType := make(map[model.AIAnalysisType]string, 7)

	var mu sync.Mutex
	g, gCtx := errgroup.WithContext(ctx)

	run := func(agentType model.AIAnalysisType, compositeField string, fn func() (any, string, error)) {
		g.Go(func() error {
			agentStart := time.Now()

			rec := &model.AIAnalysis{
				UserTgID:           userID,
				PinterestAccountID: &accountID,
				AnalysisType:       agentType,
				Status:             model.AIAnalysisStatusRunning,
			}
			if err := s.repo.CreateAIAnalysis(gCtx, rec); err != nil {
				mu.Lock()
				result.PerAgent[string(agentType)] = AgentOutcome{Error: err.Error()}
				mu.Unlock()
				return nil
			}

			parsed, raw, err := fn()
			if err != nil {
				errMsg := err.Error()
				_ = s.repo.UpdateAIAnalysisStatus(context.Background(), rec.ID, model.AIAnalysisStatusFailed, &errMsg)
				mu.Lock()
				result.PerAgent[string(agentType)] = AgentOutcome{
					AnalysisID: rec.ID,
					DurationMs: time.Since(agentStart).Milliseconds(),
					Error:      errMsg,
				}
				mu.Unlock()
				return nil
			}

			var resultJSON string
			if parsed != nil {
				if b, err := json.Marshal(parsed); err == nil {
					resultJSON = string(b)
				}
			}
			_ = s.repo.UpdateAIAnalysisResult(gCtx, rec.ID, raw, resultJSON)
			_ = s.repo.UpdateOnboardingCompositeField(gCtx, composite.ID, compositeField, rec.ID)

			mu.Lock()
			result.PerAgent[string(agentType)] = AgentOutcome{
				AnalysisID: rec.ID,
				DurationMs: time.Since(agentStart).Milliseconds(),
			}
			rawByType[agentType] = raw
			result.CompletedCount++
			mu.Unlock()
			return nil
		})
	}

	run(model.AIAnalysisTypeOnboardingTrends, "trends_analysis_id", func() (any, string, error) {
		return s.gemini.AnalyzeOnboardingTrends(gCtx, acctCtx)
	})
	run(model.AIAnalysisTypeOnboardingStats, "stats_analysis_id", func() (any, string, error) {
		return s.gemini.AnalyzeOnboardingStats(gCtx, acctCtx)
	})
	run(model.AIAnalysisTypeOnboardingSEO, "seo_analysis_id", func() (any, string, error) {
		return s.gemini.AnalyzeOnboardingSEO(gCtx, acctCtx)
	})
	run(model.AIAnalysisTypeOnboardingContent, "content_analysis_id", func() (any, string, error) {
		return s.gemini.AnalyzeOnboardingContent(gCtx, acctCtx)
	})
	run(model.AIAnalysisTypeOnboardingCompetitor, "competitor_analysis_id", func() (any, string, error) {
		return s.gemini.AnalyzeOnboardingCompetitor(gCtx, acctCtx)
	})
	run(model.AIAnalysisTypeOnboardingAudience, "audience_analysis_id", func() (any, string, error) {
		return s.gemini.AnalyzeOnboardingAudience(gCtx, acctCtx)
	})
	run(model.AIAnalysisTypeOnboardingCampaignPlan, "campaign_plan_analysis_id", func() (any, string, error) {
		return s.gemini.AnalyzeOnboardingCampaignPlan(gCtx, acctCtx)
	})

	// errgroup.Wait blocks until every agent goroutine returns.
	// The wall-clock time of this call is what proves parallelism works:
	// if it is close to max(agent_i), all seven agents ran concurrently.
	_ = g.Wait()

	// Eighth agent — the critic — runs sequentially after the seven parallel
	// agents finish.  It reads their raw JSONs from rawByType and synthesises
	// a coherent plan, flagging contradictions between agents.  Graceful: any
	// failure here is logged but does not affect the composite status.
	if result.CompletedCount >= 3 {
		s.runOnboardingCritique(ctx, composite.ID, userID, accountID, rawByType, result)
	}

	final := model.OnboardingCompositeStatusCompleted
	if result.CompletedCount < result.TotalCount {
		final = model.OnboardingCompositeStatusCompletedPartial
	}
	now := time.Now().UTC()
	_ = s.repo.SetOnboardingCompositeStatus(ctx, composite.ID, final, &now)

	result.DurationMs = time.Since(start).Milliseconds()
	return result, nil
}

// runOnboardingCritique invokes the 8-th (critic) agent.
// Best-effort: any failure is logged and ignored.
func (s *service) runOnboardingCritique(
	ctx context.Context,
	compositeID, userID, accountID int64,
	rawByType map[model.AIAnalysisType]string,
	result *OnboardingResult,
) {
	start := time.Now()

	rec := &model.AIAnalysis{
		UserTgID:           userID,
		PinterestAccountID: &accountID,
		AnalysisType:       model.AIAnalysisTypeOnboardingCritique,
		Status:             model.AIAnalysisStatusRunning,
	}
	if err := s.repo.CreateAIAnalysis(ctx, rec); err != nil {
		s.logger.WithError(err).Warn("critique: failed to create ai_analysis record")
		return
	}

	input := model.OnboardingCritiqueInput{
		TrendsJSON:       rawByType[model.AIAnalysisTypeOnboardingTrends],
		StatsJSON:        rawByType[model.AIAnalysisTypeOnboardingStats],
		SEOJSON:          rawByType[model.AIAnalysisTypeOnboardingSEO],
		ContentJSON:      rawByType[model.AIAnalysisTypeOnboardingContent],
		CompetitorJSON:   rawByType[model.AIAnalysisTypeOnboardingCompetitor],
		AudienceJSON:     rawByType[model.AIAnalysisTypeOnboardingAudience],
		CampaignPlanJSON: rawByType[model.AIAnalysisTypeOnboardingCampaignPlan],
	}

	parsed, raw, err := s.gemini.SynthesizeOnboardingCritique(ctx, input)
	if err != nil {
		errMsg := err.Error()
		_ = s.repo.UpdateAIAnalysisStatus(ctx, rec.ID, model.AIAnalysisStatusFailed, &errMsg)
		s.logger.WithError(err).Warn("critique: Gemini synthesis failed")
		return
	}

	var resultJSON string
	if parsed != nil {
		if b, mErr := json.Marshal(parsed); mErr == nil {
			resultJSON = string(b)
		}
	}
	_ = s.repo.UpdateAIAnalysisResult(ctx, rec.ID, raw, resultJSON)
	_ = s.repo.UpdateOnboardingCompositeField(ctx, compositeID, "critique_analysis_id", rec.ID)

	result.PerAgent[string(model.AIAnalysisTypeOnboardingCritique)] = AgentOutcome{
		AnalysisID: rec.ID,
		DurationMs: time.Since(start).Milliseconds(),
	}
	s.logger.WithField("critique_analysis_id", rec.ID).Info("critique: synthesis complete")
}
