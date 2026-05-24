package pintext

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"thesis/pkg/gemini"
)

type VisionRequest struct {
	ImageURL string
	Brief    string
	Style    string

	NeedTitle       bool
	NeedDescription bool

	MaxTitleChars       int
	MaxDescriptionChars int
	MaxRetries          int
}

func (g *Generator) GenerateFromImage(ctx context.Context, apiKey string, req VisionRequest) (string, string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return "", "", errors.New("pintext: api key is empty")
	}

	imageURL := strings.TrimSpace(req.ImageURL)
	if imageURL == "" {
		return "", "", errors.New("pintext: image url is empty")
	}

	brief := sanitizeText(req.Brief)
	style := strings.TrimSpace(req.Style)
	if brief == "" && style == "" {
		return "", "", errors.New("pintext: brief/style is empty")
	}

	needTitle := req.NeedTitle
	needDescription := req.NeedDescription
	if !needTitle && !needDescription {
		return "", "", errors.New("pintext: need_title/need_description is false")
	}

	maxTitleChars := req.MaxTitleChars
	if maxTitleChars <= 0 {
		maxTitleChars = 100
	}
	maxDescriptionChars := req.MaxDescriptionChars
	if maxDescriptionChars <= 0 {
		maxDescriptionChars = 500
	}

	maxRetries := req.MaxRetries
	if maxRetries <= 0 {
		maxRetries = defaultMaxRetries
	}
	if maxRetries < 1 {
		maxRetries = 1
	}

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"title": map[string]any{
				"type": "string",
			},
			"description": map[string]any{
				"type": "string",
			},
		},
		"required":             requiredFields(needTitle, needDescription),
		"additionalProperties": false,
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		return "", "", err
	}

	body := geminiChatCompletionReq{
		Messages: []geminiMessage{
			{
				Role: "developer",
				Content: []geminiContentPart{
					{Type: "text", Text: buildVisionDeveloperInstructions(needTitle, needDescription, maxTitleChars, maxDescriptionChars)},
				},
			},
			{
				Role: "user",
				Content: []geminiContentPart{
					{Type: "text", Text: buildVisionUserContext(brief, style)},
					{Type: "image_url", ImageURL: &geminiImageURL{URL: imageURL}},
				},
			},
		},
		Stream:         false,
		IncludeThought: false,
		ResponseFormat: &geminiResponseFormat{
			Type: "json_schema",
			JSONSchema: geminiJSONSchema{
				Name:   "structured_output",
				Strict: true,
				Schema: schemaBytes,
			},
		},
	}

	// SDK path.
	if g.GeminiClient != nil {
		devText := buildVisionDeveloperInstructions(needTitle, needDescription, maxTitleChars, maxDescriptionChars)
		userText := buildVisionUserContext(brief, style)

		var lastErr error
		for attempt := 1; attempt <= maxRetries; attempt++ {
			_ = attempt
			resp, err := g.GeminiClient.ChatMultimodal(ctx, devText, userText, []string{imageURL}, gemini.ChatOptions{
				ResponseFormat: &gemini.ResponseFormat{
					Type: "json_schema",
					JSONSchema: gemini.JSONSchema{
						Name:   "structured_output",
						Strict: true,
						Schema: schema,
					},
				},
			})
			if err != nil {
				lastErr = err
				continue
			}
			var out struct {
				Title       string `json:"title"`
				Description string `json:"description"`
			}
			if err := json.Unmarshal([]byte(resp), &out); err != nil {
				extracted := extractJSONObject(resp)
				if extracted == "" {
					lastErr = err
					continue
				}
				if err := json.Unmarshal([]byte(extracted), &out); err != nil {
					lastErr = err
					continue
				}
			}
			title := strings.TrimSpace(out.Title)
			description := strings.TrimSpace(out.Description)
			if !needTitle {
				title = ""
			} else {
				title = truncateChars(title, maxTitleChars)
			}
			if !needDescription {
				description = ""
			} else {
				description = truncateChars(description, maxDescriptionChars)
			}
			if needTitle && title == "" {
				lastErr = fmt.Errorf("pintext: empty title")
				continue
			}
			if needDescription && description == "" {
				lastErr = fmt.Errorf("pintext: empty description")
				continue
			}
			return title, description, nil
		}
		return "", "", lastErr
	}

	endpoint := strings.TrimSpace(g.Endpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		var out struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		}
		if err := g.doGemini(ctx, endpoint, apiKey, body, &out); err != nil {
			lastErr = err
			continue
		}

		title := strings.TrimSpace(out.Title)
		description := strings.TrimSpace(out.Description)

		if !needTitle {
			title = ""
		} else {
			title = truncateChars(title, maxTitleChars)
		}
		if !needDescription {
			description = ""
		} else {
			description = truncateChars(description, maxDescriptionChars)
		}

		if needTitle && title == "" {
			lastErr = fmt.Errorf("pintext: empty title")
			continue
		}
		if needDescription && description == "" {
			lastErr = fmt.Errorf("pintext: empty description")
			continue
		}

		return title, description, nil
	}

	return "", "", lastErr
}

func requiredFields(needTitle bool, needDescription bool) []string {
	required := make([]string, 0, 2)
	if needTitle {
		required = append(required, "title")
	}
	if needDescription {
		required = append(required, "description")
	}
	return required
}

func buildVisionDeveloperInstructions(needTitle bool, needDescription bool, maxTitleChars int, maxDescriptionChars int) string {
	lines := []string{
		"Ты — копирайтер BoostPin для Pinterest.",
		"",
		"Задача: сгенерировать текст для пина, строго опираясь на «Бриф» и «Стиль текста».",
		"Картинка — только для уточнения деталей и извлечения реального текста, который на ней виден. Не додумывай то, чего нет.",
		"",
		"Правила:",
		"- Не вставляй ссылки/URL.",
		"- Не добавляй хэштеги, если это прямо не указано в «Стиль текста».",
		"- Не упоминай, что текст сгенерирован нейросетью.",
	}
	if needTitle {
		lines = append(lines, fmt.Sprintf("- Заголовок: до %d символов.", maxTitleChars))
	} else {
		lines = append(lines, "- Поле title заполни пустой строкой.")
	}
	if needDescription {
		lines = append(lines, fmt.Sprintf("- Описание: до %d символов.", maxDescriptionChars))
	} else {
		lines = append(lines, "- Поле description заполни пустой строкой.")
	}

	lines = append(lines, "", "Ответ верни строго в JSON по схеме.")
	return strings.Join(lines, "\n")
}

func buildVisionUserContext(brief string, style string) string {
	var sb strings.Builder
	if brief != "" {
		sb.WriteString("Бриф:\n")
		sb.WriteString(brief)
		sb.WriteString("\n\n")
	}
	if style != "" {
		sb.WriteString("Стиль текста:\n")
		sb.WriteString(style)
		sb.WriteString("\n\n")
	}
	sb.WriteString("Сгенерируй текст по брифу, учитывая видимое на картинке.")
	return strings.TrimSpace(sb.String())
}

