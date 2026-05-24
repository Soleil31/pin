package prompt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"thesis/pkg/gemini"
)

const (
	defaultEndpoint   = "https://api.kie.ai/gemini-3-pro/v1/chat/completions"
	defaultTimeout    = 60 * time.Second
	defaultMaxRetries = 3
	defaultVariants   = 3
	defaultMaxChars   = 900
)

type Request struct {
	Prompt   string
	Variants int
	MaxChars int

	// Optional context.
	Goal      string
	ModelName string

	// Optional reference images to guide prompt improvement.
	Images []string

	MaxRetries int
}

type Generator struct {
	Endpoint     string
	HTTPClient   *http.Client
	GeminiClient *gemini.Client
}

func NewGenerator() *Generator {
	return &Generator{
		Endpoint: defaultEndpoint,
		HTTPClient: &http.Client{
			Timeout: defaultTimeout,
		},
	}
}

func (g *Generator) Improve(ctx context.Context, apiKey string, req Request) ([]string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return fallback(req), errors.New("prompt: api key is empty")
	}

	prompt := sanitizeText(req.Prompt)
	if prompt == "" {
		return fallback(req), errors.New("prompt: input prompt is empty")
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
		return fallback(req), err
	}

	developerText := buildDeveloperInstructions(variantsN, maxChars)
	userText := buildUserContext(prompt, req.Goal, req.ModelName)

	// Build user content parts
	userContent := []geminiContentPart{
		{Type: "text", Text: userText},
	}

	// Add reference images if provided (up to 3)
	imgCount := 0
	for _, imgURL := range req.Images {
		imgURL = strings.TrimSpace(imgURL)
		if imgURL == "" {
			continue
		}
		if !strings.HasPrefix(imgURL, "http://") && !strings.HasPrefix(imgURL, "https://") {
			continue
		}
		userContent = append(userContent, geminiContentPart{
			Type:     "image_url",
			ImageURL: &geminiImageURL{URL: imgURL},
		})
		imgCount++
		if imgCount >= 3 {
			break
		}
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
				Content: userContent,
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
		return fallback(req), err
	}

	// SDK path: use GeminiClient when available.
	if g.GeminiClient != nil {
		developerText := buildDeveloperInstructions(variantsN, maxChars)
		userText := buildUserContext(prompt, req.Goal, req.ModelName)
		schema := map[string]any{
			"type": "object",
			"properties": map[string]any{
				"variants": map[string]any{
					"type":  "array",
					"items": map[string]any{"type": "string"},
				},
			},
			"required":             []string{"variants"},
			"additionalProperties": false,
		}
		opts := gemini.ChatOptions{
			ResponseFormat: &gemini.ResponseFormat{
				Type: "json_schema",
				JSONSchema: gemini.JSONSchema{
					Name:   "structured_output",
					Strict: true,
					Schema: schema,
				},
			},
		}

		var lastErr error
		for attempt := 1; attempt <= maxRetries; attempt++ {
			var contentStr string
			var err error
			if len(req.Images) > 0 {
				contentStr, err = g.GeminiClient.ChatMultimodal(ctx, developerText, userText, req.Images, opts)
			} else {
				contentStr, err = g.GeminiClient.ChatWithMessages(ctx, []gemini.Message{
					{Role: "developer", Content: developerText},
					{Role: "user", Content: userText},
				}, opts)
			}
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
		return fallback(req), lastErr
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return fallback(req), err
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

	return fallback(req), lastErr
}

func fallback(req Request) []string {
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

	p := truncateChars(sanitizeText(req.Prompt), maxChars)
	out := make([]string, 0, variantsN)
	for len(out) < variantsN {
		out = append(out, p)
	}
	return out
}

func buildDeveloperInstructions(variantsN int, maxChars int) string {
	if variantsN <= 0 {
		variantsN = defaultVariants
	}
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}

	return fmt.Sprintf(
		"Ты улучшаешь промпты для генерации изображения пина (Pinterest).\n\n"+
			"Задача: по черновому промпту сделай %d варианта улучшенного промпта.\n\n"+
			"Правила:\n"+
			"- Пиши на том же языке, что и вход.\n"+
			"- Если приложены референсные изображения — внимательно изучи их стиль, цвета, композицию и учти при улучшении промпта.\n"+
			"- Поясняй визуал: объект/сюжет, фон, стиль, свет, композиция, цвета, материалы.\n"+
			"- Если пользователь упомянул текст на изображении — сохрани его дословно.\n"+
			"- Добавь аккуратные детали для читаемого текста (типографика, контраст, безопасные поля).\n"+
			"- Никаких URL/ссылок, никаких хэштегов, никаких @упоминаний.\n"+
			"- Без \"водяных знаков\", \"логотипов\", \"артефактов\".\n"+
			"- Каждый вариант: не более %d символов.\n\n"+
			"Выведи строго JSON по схеме: {\"variants\":[\"...\",\"...\",...]}.",
		variantsN,
		maxChars,
	)
}

func buildUserContext(prompt, goal, modelName string) string {
	sb := strings.Builder{}
	sb.WriteString("Исходный промпт:\n")
	sb.WriteString(prompt)
	if goal = sanitizeText(goal); goal != "" {
		sb.WriteString("\n\nЦель:\n")
		sb.WriteString(goal)
	}
	if modelName = sanitizeText(modelName); modelName != "" {
		sb.WriteString("\n\nМодель генерации:\n")
		sb.WriteString(modelName)
	}
	return sb.String()
}

func sanitizeVariants(variants []string, want int, maxChars int) ([]string, []string) {
	var issues []string
	if want <= 0 {
		want = defaultVariants
	}
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}

	clean := make([]string, 0, len(variants))
	for _, v := range variants {
		s := truncateChars(sanitizeText(v), maxChars)
		if s == "" {
			continue
		}
		clean = append(clean, s)
	}

	if len(clean) < want {
		issues = append(issues, "not_enough_variants")
		return clean, issues
	}

	// If model returned more than requested, keep first N for stable UI.
	if len(clean) > want {
		clean = clean[:want]
	}

	for i := range clean {
		if clean[i] == "" {
			issues = append(issues, fmt.Sprintf("empty_variant_%d", i+1))
		}
		if utf8.RuneCountInString(clean[i]) > maxChars {
			issues = append(issues, fmt.Sprintf("too_long_variant_%d", i+1))
		}
	}

	if len(issues) > 0 {
		return clean, issues
	}
	return clean, nil
}

type geminiChatCompletionReq struct {
	Messages       []geminiMessage       `json:"messages"`
	Stream         bool                  `json:"stream"`
	IncludeThought bool                  `json:"include_thoughts,omitempty"`
	ResponseFormat *geminiResponseFormat `json:"response_format,omitempty"`
}

type geminiMessage struct {
	Role    string              `json:"role"`
	Content []geminiContentPart `json:"content"`
}

type geminiContentPart struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	ImageURL *geminiImageURL `json:"image_url,omitempty"`
}

type geminiImageURL struct {
	URL string `json:"url"`
}

type geminiResponseFormat struct {
	Type       string           `json:"type"`
	JSONSchema geminiJSONSchema `json:"json_schema"`
}

type geminiJSONSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

type geminiChatCompletionResp struct {
	Choices []struct {
		Message struct {
			Content any `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func contentToString(v any) (string, error) {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(stripCodeFences(t)), nil
	case []any:
		var sb strings.Builder
		for _, item := range t {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			typ, _ := m["type"].(string)
			if typ != "text" {
				continue
			}
			txt, _ := m["text"].(string)
			if strings.TrimSpace(txt) == "" {
				continue
			}
			if sb.Len() > 0 {
				sb.WriteString("\n")
			}
			sb.WriteString(txt)
		}
		return strings.TrimSpace(stripCodeFences(sb.String())), nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(stripCodeFences(string(b))), nil
	}
}

func stripCodeFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSpace(s)
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = s[i+1:]
		}
		if j := strings.LastIndex(s, "```"); j >= 0 {
			s = s[:j]
		}
	}
	return strings.TrimSpace(s)
}

func extractJSONObject(s string) string {
	s = strings.TrimSpace(s)
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start < 0 || end < 0 || end <= start {
		return ""
	}
	return strings.TrimSpace(s[start : end+1])
}

func truncateBytes(b []byte, max int) string {
	if max <= 0 || len(b) <= max {
		return string(b)
	}
	return string(b[:max]) + "…"
}

func truncateChars(s string, max int) string {
	s = strings.TrimSpace(s)
	if s == "" || max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}

	var b strings.Builder
	b.Grow(len(s))
	count := 0
	for _, r := range s {
		if count >= max {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}

var (
	urlLikeRe     = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`)
	telegramURLRe = regexp.MustCompile(`(?i)\b(?:t\.me/|telegram\.me/)\S+`)
	hashtagRe     = regexp.MustCompile(`(?m)(?:^|\s)#[^\s#]+`)
	multiSpaceRe  = regexp.MustCompile(`\s+`)
)

func sanitizeText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = urlLikeRe.ReplaceAllString(s, "")
	s = telegramURLRe.ReplaceAllString(s, "")
	s = hashtagRe.ReplaceAllString(s, "")
	s = multiSpaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
