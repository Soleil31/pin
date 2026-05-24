package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"thesis/internal/model"
)

// SynthesizeOnboardingCritique is the 8-th agent in the onboarding pipeline —
// the critic.  Unlike the other seven agents, it does NOT run in parallel
// with them; it consumes their outputs after g.Wait() and produces a coherent
// synthesis that flags contradictions between agents, lists aligned
// observations and ranks concrete actions.
//
// This upgrades the pipeline from a pure fan-out/aggregate pattern into a
// multi-agent collaboration pattern: the critic is a consumer of the other
// agents' work, with an explicit meta-reasoning role over their outputs.
//
// The critic does NOT call Google Search — it reasons over the aggregated
// data that the grounded agents already gathered.  This keeps it fast
// (single LLM call, no external I/O) and deterministic relative to the
// inputs it sees.
func (c *Client) SynthesizeOnboardingCritique(ctx context.Context, input model.OnboardingCritiqueInput) (*model.OnboardingCritiqueResult, string, error) {
	prompt := buildCritiquePrompt(input)

	temperature := 0.2 // low: we want a disciplined synthesis, not creativity
	opts := ChatOptions{
		UseGoogleSearch: false,
		ReasoningEffort: "medium",
		IncludeThoughts: false,
		Temperature:     &temperature,
		ResponseFormat: &ResponseFormat{
			Type: "json_schema",
			JSONSchema: JSONSchema{
				Name:   "onboarding_critique_result",
				Strict: true,
				Schema: schemaOnboardingCritiqueResult(),
			},
		},
	}

	content, err := c.Chat(ctx, prompt, opts)
	if err != nil {
		return nil, "", fmt.Errorf("synthesize onboarding critique: %w", err)
	}

	var result model.OnboardingCritiqueResult
	cleanContent := cleanJSONResponse(content)
	if err := json.Unmarshal([]byte(cleanContent), &result); err != nil {
		return nil, cleanContent, fmt.Errorf("synthesize onboarding critique: decode: %w", err)
	}

	return &result, cleanContent, nil
}

// buildCritiquePrompt composes the system prompt for the critic.  Empty
// JSON fields are replaced with an explicit "(agent failed)" marker so
// that the critic can mention partial failures in its synthesis.
func buildCritiquePrompt(input model.OnboardingCritiqueInput) string {
	nonEmpty := func(s string) string {
		if strings.TrimSpace(s) == "" {
			return "(agent failed or skipped)"
		}
		return s
	}

	var sb strings.Builder
	sb.WriteString("Ты — агент-критик мультиагентной системы контент-маркетинга для Pinterest.\n")
	sb.WriteString("Твоя задача: изучить результаты 7 независимых агентов-аналитиков, ")
	sb.WriteString("найти противоречия и согласованные выводы, синтезировать единый план действий.\n\n")
	sb.WriteString("Ты НЕ проводишь собственный поиск и НЕ используешь внешние данные — ")
	sb.WriteString("ты работаешь только с тем, что видят ниже семь других агентов.\n\n")

	if strings.TrimSpace(input.DetectedNiche) != "" {
		sb.WriteString("НИША АККАУНТА: ")
		sb.WriteString(input.DetectedNiche)
		sb.WriteString("\n\n")
	}

	sb.WriteString("РЕЗУЛЬТАТЫ АГЕНТОВ (JSON):\n\n")
	sb.WriteString("1. Trends agent:\n")
	sb.WriteString(nonEmpty(input.TrendsJSON))
	sb.WriteString("\n\n2. Stats agent:\n")
	sb.WriteString(nonEmpty(input.StatsJSON))
	sb.WriteString("\n\n3. SEO agent:\n")
	sb.WriteString(nonEmpty(input.SEOJSON))
	sb.WriteString("\n\n4. Content strategy agent:\n")
	sb.WriteString(nonEmpty(input.ContentJSON))
	sb.WriteString("\n\n5. Competitor agent:\n")
	sb.WriteString(nonEmpty(input.CompetitorJSON))
	sb.WriteString("\n\n6. Audience agent:\n")
	sb.WriteString(nonEmpty(input.AudienceJSON))
	sb.WriteString("\n\n7. Campaign plan agent:\n")
	sb.WriteString(nonEmpty(input.CampaignPlanJSON))

	sb.WriteString("\n\nЧТО ТРЕБУЕТСЯ:\n")
	sb.WriteString("- contradictions: конкретные противоречия между выводами агентов ")
	sb.WriteString("(например, SEO-агент рекомендует одно, контент-агент — несовместимое). ")
	sb.WriteString("Пиши короткими фразами, цитируя агентов по имени.\n")
	sb.WriteString("- alignments: наоборот — места, где независимые агенты пришли к одному выводу. ")
	sb.WriteString("Это самые надёжные инсайты.\n")
	sb.WriteString("- priority_actions: 3–5 конкретных шагов для пользователя, ранжированных по важности. ")
	sb.WriteString("Если агенты противоречат — в плане выбери сторону и обоснуй.\n")
	sb.WriteString("- confidence_score: 0–100, насколько ты уверен в синтезе. ")
	sb.WriteString("Если какие-то агенты упали — оценка должна быть ниже.\n")
	sb.WriteString("- synthesized_plan: 3–5 предложений — связный план на основе консенсуса.\n")
	sb.WriteString("- summary: 1–2 предложения — самое главное, что стоит донести пользователю.\n\n")
	sb.WriteString("Отвечай ТОЛЬКО валидным JSON по схеме выше, без комментариев и markdown.")

	return sb.String()
}

// schemaOnboardingCritiqueResult describes the strict JSON schema of the
// critic's output.  Mirrors the shape of model.OnboardingCritiqueResult.
func schemaOnboardingCritiqueResult() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"contradictions": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"alignments": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"priority_actions": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"confidence_score": map[string]interface{}{"type": "integer"},
			"synthesized_plan": map[string]interface{}{"type": "string"},
			"summary":          map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"contradictions",
			"alignments",
			"priority_actions",
			"confidence_score",
			"synthesized_plan",
			"summary",
		},
	}
}
