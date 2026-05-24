package prompt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"thesis/pkg/gemini"
)

type GenerateFromImagesRequest struct {
	ImageURLs []string
	Variants  int
	MaxChars  int

	// Optional context.
	Goal      string
	ModelName string

	MaxRetries int
}

func (g *Generator) GenerateFromImages(ctx context.Context, apiKey string, req GenerateFromImagesRequest) ([]string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return fallbackGenerateFromImages(req), errors.New("prompt: api key is empty")
	}

	images := make([]string, 0, len(req.ImageURLs))
	for _, u := range req.ImageURLs {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		images = append(images, u)
	}
	if len(images) == 0 {
		return fallbackGenerateFromImages(req), errors.New("prompt: image urls are empty")
	}

	endpoint := strings.TrimSpace(g.Endpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
	}

	variantsN := req.Variants
	if variantsN <= 0 {
		variantsN = defaultVariants
	}
	if variantsN < 1 {
		variantsN = 1
	}
	if variantsN > 5 {
		variantsN = 5
	}

	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}

	maxRetries := req.MaxRetries
	if maxRetries <= 0 {
		maxRetries = defaultMaxRetries
	}
	if maxRetries < 1 {
		maxRetries = 1
	}

	if g.HTTPClient == nil {
		g.HTTPClient = &http.Client{Timeout: defaultTimeout}
	}

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"variants": map[string]any{
				"type":     "array",
				"minItems": variantsN,
				"maxItems": variantsN,
				"items": map[string]any{
					"type": "string",
				},
			},
		},
		"required":             []string{"variants"},
		"additionalProperties": false,
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		return fallbackGenerateFromImages(req), err
	}

	developerText := buildGenerateFromImagesDeveloperInstructions(variantsN, maxChars)
	userText := buildGenerateFromImagesUserContext(req.Goal, req.ModelName)

	// SDK path.
	if g.GeminiClient != nil {
		var lastErr error
		for attempt := 1; attempt <= maxRetries; attempt++ {
			_ = attempt
			resp, err := g.GeminiClient.ChatMultimodal(ctx, developerText, userText, images, gemini.ChatOptions{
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
				Variants []string `json:"variants"`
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
			clean, issues := sanitizeVariants(out.Variants, variantsN, maxChars)
			if len(issues) > 0 {
				lastErr = fmt.Errorf("prompt: invalid variants: %s", strings.Join(issues, ", "))
				continue
			}
			return clean, nil
		}
		return fallbackGenerateFromImages(req), lastErr
	}

	userParts := make([]geminiContentPart, 0, 1+len(images))
	userParts = append(userParts, geminiContentPart{
		Type: "text",
		Text: userText,
	})
	for _, u := range images {
		userParts = append(userParts, geminiContentPart{
			Type:     "image_url",
			ImageURL: &geminiImageURL{URL: u},
		})
	}

	body := geminiChatCompletionReq{
		Messages: []geminiMessage{
			{
				Role: "developer",
				Content: []geminiContentPart{
					{Type: "text", Text: developerText},
				},
			},
			{
				Role:    "user",
				Content: userParts,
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

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return fallbackGenerateFromImages(req), err
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return fallbackGenerateFromImages(req), err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", apiKey))

		resp, err := g.HTTPClient.Do(httpReq)
		if err != nil {
			lastErr = err
			continue
		}
		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("prompt: gemini status=%d body=%s", resp.StatusCode, truncateBytes(respBody, 2048))
			continue
		}

		var parsed geminiChatCompletionResp
		if err := json.Unmarshal(respBody, &parsed); err != nil {
			lastErr = fmt.Errorf("prompt: gemini parse failed: %w", err)
			continue
		}
		if len(parsed.Choices) == 0 {
			lastErr = fmt.Errorf("prompt: gemini returned no choices, body=%s", truncateBytes(respBody, 2048))
			continue
		}

		contentStr, err := contentToString(parsed.Choices[0].Message.Content)
		if err != nil {
			lastErr = err
			continue
		}

		var out struct {
			Variants []string `json:"variants"`
		}
		if err := json.Unmarshal([]byte(contentStr), &out); err != nil {
			extracted := extractJSONObject(contentStr)
			if extracted == "" {
				lastErr = err
				continue
			}
			if err := json.Unmarshal([]byte(extracted), &out); err != nil {
				lastErr = err
				continue
			}
		}

		clean, issues := sanitizeVariants(out.Variants, variantsN, maxChars)
		if len(issues) > 0 {
			lastErr = fmt.Errorf("prompt: invalid variants: %s", strings.Join(issues, ", "))
			continue
		}

		return clean, nil
	}

	return fallbackGenerateFromImages(req), lastErr
}

func fallbackGenerateFromImages(req GenerateFromImagesRequest) []string {
	variantsN := req.Variants
	if variantsN <= 0 {
		variantsN = defaultVariants
	}
	if variantsN < 1 {
		variantsN = 1
	}
	if variantsN > 5 {
		variantsN = 5
	}

	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}

	samples := []string{
		"Главный объект с референса в центре кадра, светлый чистый фон, минимализм, мягкий свет, аккуратная типографика, крупный читаемый заголовок, высокий контраст, без артефактов",
		"Главный объект с референса в lifestyle-сцене, естественный свет, тёплая палитра, лёгкое боке, современный стиль, место под текст сверху/снизу, чистая композиция",
		"Коллаж 3–4 ракурса объекта с референса, белый фон, заголовок сверху, подписи/плашки, ровные отступы, аккуратные тени, читаемый текст",
	}

	out := make([]string, 0, variantsN)
	for len(out) < variantsN {
		idx := len(out) % len(samples)
		out = append(out, truncateChars(samples[idx], maxChars))
	}
	return out
}

func buildGenerateFromImagesDeveloperInstructions(variantsN int, maxChars int) string {
	if variantsN <= 0 {
		variantsN = defaultVariants
	}
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}

	return fmt.Sprintf(
		"Ты генерируешь промпты для генерации изображения Pinterest-пина.\n\n"+
			"Сделай %d вариантов.\n\n"+
			"Правила:\n"+
			"- В каждом промпте опиши: объект/сюжет, фон, стиль, свет, композицию, цвета/материалы.\n"+
			"- Добавь рекомендации по читаемому тексту (типографика, контраст, безопасные поля), если текст уместен.\n"+
			"- Учитывай изображения-референсы: сохраняй тему и стиль, но варианты делай разными.\n"+
			"- Никаких URL/ссылок, никаких хэштегов, никаких @упоминаний.\n"+
			"- Без \"водяных знаков\", \"логотипов\", \"артефактов\".\n"+
			"- Каждый вариант: не более %d символов.\n\n"+
			"Выведи строго JSON по схеме: {\"variants\":[\"...\",\"...\",...]}.",
		variantsN,
		maxChars,
	)
}

func buildGenerateFromImagesUserContext(goal, modelName string) string {
	sb := strings.Builder{}
	sb.WriteString("Ниже — референсные изображения.\n")
	sb.WriteString("Сгенерируй промпты для генерации пина по этим референсам.\n")

	if goal = sanitizeText(goal); goal != "" {
		sb.WriteString("\nЦель:\n")
		sb.WriteString(goal)
		sb.WriteString("\n")
	}
	if modelName = sanitizeText(modelName); modelName != "" {
		sb.WriteString("\nМодель генерации:\n")
		sb.WriteString(modelName)
		sb.WriteString("\n")
	}

	return strings.TrimSpace(sb.String())
}
