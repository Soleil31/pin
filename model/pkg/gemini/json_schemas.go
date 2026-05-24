package gemini

func schemaAccountDeepResult() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"score": map[string]interface{}{"type": "integer"},
			"strengths": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"weaknesses": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"recommendations": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"top_boards": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"primary_country":  map[string]interface{}{"type": "string"},
			"primary_language": map[string]interface{}{"type": "string"},
			"summary":          map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"score",
			"strengths",
			"weaknesses",
			"recommendations",
			"top_boards",
			"primary_country",
			"primary_language",
			"summary",
		},
	}
}

func schemaPinterestTrendsResult() map[string]interface{} {
	trendTopic := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"name":        map[string]interface{}{"type": "string"},
			"description": map[string]interface{}{"type": "string"},
			"growth":      map[string]interface{}{"type": "string"},
		},
		"required": []string{"name", "description", "growth"},
	}

	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"trending_topics": map[string]interface{}{
				"type":  "array",
				"items": trendTopic,
			},
			"recommended_tags": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"content_ideas": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"trend_forecast": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"summary": map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"trending_topics",
			"recommended_tags",
			"content_ideas",
			"trend_forecast",
			"summary",
		},
	}
}

func schemaOnboardingTrendsResult() map[string]interface{} {
	trendTopic := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"name":        map[string]interface{}{"type": "string"},
			"description": map[string]interface{}{"type": "string"},
			"growth":      map[string]interface{}{"type": "string"},
		},
		"required": []string{"name", "description", "growth"},
	}

	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"current_trends": map[string]interface{}{
				"type":  "array",
				"items": trendTopic,
			},
			"matching_trends": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"trend_keywords": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"recommendations": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"summary": map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"current_trends",
			"matching_trends",
			"trend_keywords",
			"recommendations",
			"summary",
		},
	}
}

func schemaOnboardingStatsResult() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"overall_score":   map[string]interface{}{"type": "integer"},
			"engagement_rate": map[string]interface{}{"type": "string"},
			"growth_trend":    map[string]interface{}{"type": "string"},
			"weak_metrics": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"strong_metrics": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"improvement_actions": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"summary": map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"overall_score",
			"engagement_rate",
			"growth_trend",
			"weak_metrics",
			"strong_metrics",
			"improvement_actions",
			"summary",
		},
	}
}

func schemaOnboardingSEOResult() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"title_score":       map[string]interface{}{"type": "integer"},
			"description_score": map[string]interface{}{"type": "integer"},
			"keyword_gaps": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"optimal_keywords": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"title_templates": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"desc_templates": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"summary": map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"title_score",
			"description_score",
			"keyword_gaps",
			"optimal_keywords",
			"title_templates",
			"desc_templates",
			"summary",
		},
	}
}

func schemaOnboardingContentResult() map[string]interface{} {
	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"content_types": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"viral_patterns": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"content_calendar": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"image_styles": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"posting_frequency": map[string]interface{}{"type": "string"},
			"summary":           map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"content_types",
			"viral_patterns",
			"content_calendar",
			"image_styles",
			"posting_frequency",
			"summary",
		},
	}
}

func schemaOnboardingCompetitorResult() map[string]interface{} {
	competitor := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"name":        map[string]interface{}{"type": "string"},
			"followers":   map[string]interface{}{"type": "string"},
			"description": map[string]interface{}{"type": "string"},
		},
		"required": []string{"name", "followers", "description"},
	}

	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"top_competitors": map[string]interface{}{
				"type":  "array",
				"items": competitor,
			},
			"competitor_gaps": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"winning_strategies": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"differentiation_tips": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"summary": map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"top_competitors",
			"competitor_gaps",
			"winning_strategies",
			"differentiation_tips",
			"summary",
		},
	}
}

func schemaOnboardingAudienceResult() map[string]interface{} {
	profile := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"age_range":    map[string]interface{}{"type": "string"},
			"gender_split": map[string]interface{}{"type": "string"},
			"locations": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"interests": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
		},
		"required": []string{"age_range", "gender_split", "locations", "interests"},
	}

	behavior := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"peak_activity_times": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"preferred_content_types": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"engagement_patterns": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
		},
		"required": []string{"peak_activity_times", "preferred_content_types", "engagement_patterns"},
	}

	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"primary_audience":  profile,
			"audience_behavior": behavior,
			"audience_pain_points": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"content_triggers": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"recommendations": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"summary": map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"primary_audience",
			"audience_behavior",
			"audience_pain_points",
			"content_triggers",
			"recommendations",
			"summary",
		},
	}
}

func schemaOnboardingCampaignPlanResult() map[string]interface{} {
	titleCfg := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"generate_each_pin": map[string]interface{}{"type": "boolean"},
			"static_title":      map[string]interface{}{"type": []string{"string", "null"}},
			"title_style":       map[string]interface{}{"type": "string"},
			"title_examples": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
		},
		"required": []string{"generate_each_pin", "static_title", "title_style", "title_examples"},
	}

	descCfg := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"generate_each_pin":  map[string]interface{}{"type": "boolean"},
			"static_description": map[string]interface{}{"type": []string{"string", "null"}},
			"description_style":  map[string]interface{}{"type": "string"},
			"description_examples": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
		},
		"required": []string{"generate_each_pin", "static_description", "description_style", "description_examples"},
	}

	schedule := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"daily_pins":       map[string]interface{}{"type": "integer"},
			"primary_country":  map[string]interface{}{"type": "string"},
			"primary_language": map[string]interface{}{"type": "string"},
			"reason":           map[string]interface{}{"type": "string"},
		},
		"required": []string{"daily_pins", "primary_country", "primary_language", "reason"},
	}

	recommendedCampaign := map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"name":            map[string]interface{}{"type": "string"},
			"description":     map[string]interface{}{"type": "string"},
			"provider":        map[string]interface{}{"type": "string"},
			"provider_reason": map[string]interface{}{"type": "string"},
			"provider_config": map[string]interface{}{
				"type":                 "object",
				"additionalProperties": true,
			},
			"prompt_template":      map[string]interface{}{"type": "string"},
			"prompt_rules":         map[string]interface{}{"type": "string"},
			"images_needed":        map[string]interface{}{"type": "boolean"},
			"images_description":   map[string]interface{}{"type": "string"},
			"title_config":         titleCfg,
			"description_config":   descCfg,
			"pin_text_style":       map[string]interface{}{"type": "string"},
			"board_recommendation": map[string]interface{}{"type": "string"},
			"schedule":             schedule,
			"require_approval":     map[string]interface{}{"type": "boolean"},
			"approval_reason":      map[string]interface{}{"type": "string"},
			"use_carousel":         map[string]interface{}{"type": "boolean"},
			"carousel_reason":      map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"name",
			"description",
			"provider",
			"provider_reason",
			"provider_config",
			"prompt_template",
			"prompt_rules",
			"images_needed",
			"images_description",
			"title_config",
			"description_config",
			"pin_text_style",
			"board_recommendation",
			"schedule",
			"require_approval",
			"approval_reason",
			"use_carousel",
			"carousel_reason",
		},
	}

	return map[string]interface{}{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]interface{}{
			"recommended_campaigns": map[string]interface{}{
				"type":  "array",
				"items": recommendedCampaign,
			},
			"general_tips": map[string]interface{}{
				"type":  "array",
				"items": map[string]interface{}{"type": "string"},
			},
			"summary": map[string]interface{}{"type": "string"},
		},
		"required": []string{
			"recommended_campaigns",
			"general_tips",
			"summary",
		},
	}
}
