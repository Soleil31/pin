package pintext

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
)

type TitleRequest struct {
	Prompt   string
	Variants int
	MaxChars int

	MaxRetries int
}

type DescriptionRequest struct {
	Prompt   string
	Title    string
	Variants int
	MaxChars int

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

func (g *Generator) GenerateTitles(ctx context.Context, apiKey string, req TitleRequest) ([]string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return fallbackTitles(req), errors.New("pintext: api key is empty")
	}

	prompt := sanitizeText(req.Prompt)
	if prompt == "" {
		return fallbackTitles(req), errors.New("pintext: prompt is empty")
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
		maxChars = 100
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
			"titles": map[string]any{
				"type":     "array",
				"minItems": variantsN,
				"maxItems": variantsN,
				"items": map[string]any{
					"type": "string",
				},
			},
		},
		"required":             []string{"titles"},
		"additionalProperties": false,
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		return fallbackTitles(req), err
	}

	body := geminiChatCompletionReq{
		Messages: []geminiMessage{
			{
				Role: "developer",
				Content: []geminiContentPart{
					{Type: "text", Text: buildTitleDeveloperInstructions(variantsN, maxChars)},
				},
			},
			{
				Role: "user",
				Content: []geminiContentPart{
					{Type: "text", Text: buildTitleUserContext(prompt)},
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
		return g.generateWithGeminiTitles(ctx, req, variantsN, maxChars, maxRetries)
	}

	endpoint := strings.TrimSpace(g.Endpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		var out struct {
			Titles []string `json:"titles"`
		}
		if err := g.doGemini(ctx, endpoint, apiKey, body, &out); err != nil {
			lastErr = err
			continue
		}

		clean, issues := sanitizeVariants(out.Titles, variantsN, maxChars)
		if len(issues) > 0 {
			lastErr = fmt.Errorf("pintext: invalid titles: %s", strings.Join(issues, ", "))
			continue
		}

		return clean, nil
	}

	return fallbackTitles(req), lastErr
}

func (g *Generator) GenerateDescriptions(ctx context.Context, apiKey string, req DescriptionRequest) ([]string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return fallbackDescriptions(req), errors.New("pintext: api key is empty")
	}

	prompt := sanitizeText(req.Prompt)
	title := sanitizeText(req.Title)
	if prompt == "" && title == "" {
		return fallbackDescriptions(req), errors.New("pintext: prompt/title is empty")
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
		maxChars = 500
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
			"descriptions": map[string]any{
				"type":     "array",
				"minItems": variantsN,
				"maxItems": variantsN,
				"items": map[string]any{
					"type": "string",
				},
			},
		},
		"required":             []string{"descriptions"},
		"additionalProperties": false,
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		return fallbackDescriptions(req), err
	}

	body := geminiChatCompletionReq{
		Messages: []geminiMessage{
			{
				Role: "developer",
				Content: []geminiContentPart{
					{Type: "text", Text: buildDescriptionDeveloperInstructions(variantsN, maxChars)},
				},
			},
			{
				Role: "user",
				Content: []geminiContentPart{
					{Type: "text", Text: buildDescriptionUserContext(prompt, title)},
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
		return g.generateWithGeminiDescriptions(ctx, req, variantsN, maxChars, maxRetries)
	}

	endpoint := strings.TrimSpace(g.Endpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		var out struct {
			Descriptions []string `json:"descriptions"`
		}
		if err := g.doGemini(ctx, endpoint, apiKey, body, &out); err != nil {
			lastErr = err
			continue
		}

		clean, issues := sanitizeVariants(out.Descriptions, variantsN, maxChars)
		if len(issues) > 0 {
			lastErr = fmt.Errorf("pintext: invalid descriptions: %s", strings.Join(issues, ", "))
			continue
		}

		return clean, nil
	}

	return fallbackDescriptions(req), lastErr
}

func (g *Generator) geminiChat(ctx context.Context, devText, userText string, schema map[string]any) (string, error) {
	return g.GeminiClient.ChatWithMessages(ctx, []gemini.Message{
		{Role: "developer", Content: devText},
		{Role: "user", Content: userText},
	}, gemini.ChatOptions{
		ResponseFormat: &gemini.ResponseFormat{
			Type: "json_schema",
			JSONSchema: gemini.JSONSchema{
				Name:   "structured_output",
				Strict: true,
				Schema: schema,
			},
		},
	})
}

func (g *Generator) generateWithGeminiTitles(ctx context.Context, req TitleRequest, variantsN, maxChars, maxRetries int) ([]string, error) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"titles": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
		"required":             []string{"titles"},
		"additionalProperties": false,
	}
	devText := buildTitleDeveloperInstructions(variantsN, maxChars)
	userText := buildTitleUserContext(sanitizeText(req.Prompt))

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		_ = attempt
		contentStr, err := g.geminiChat(ctx, devText, userText, schema)
		if err != nil {
			lastErr = err
			continue
		}
		var out struct {
			Titles []string `json:"titles"`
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
		clean, issues := sanitizeVariants(out.Titles, variantsN, maxChars)
		if len(issues) > 0 {
			lastErr = fmt.Errorf("pintext: invalid titles: %s", strings.Join(issues, ", "))
			continue
		}
		return clean, nil
	}
	return fallbackTitles(req), lastErr
}

func (g *Generator) generateWithGeminiDescriptions(ctx context.Context, req DescriptionRequest, variantsN, maxChars, maxRetries int) ([]string, error) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"descriptions": map[string]any{
				"type":  "array",
				"items": map[string]any{"type": "string"},
			},
		},
		"required":             []string{"descriptions"},
		"additionalProperties": false,
	}
	devText := buildDescriptionDeveloperInstructions(variantsN, maxChars)
	userText := buildDescriptionUserContext(sanitizeText(req.Prompt), sanitizeText(req.Title))

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		_ = attempt
		contentStr, err := g.geminiChat(ctx, devText, userText, schema)
		if err != nil {
			lastErr = err
			continue
		}
		var out struct {
			Descriptions []string `json:"descriptions"`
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
		clean, issues := sanitizeVariants(out.Descriptions, variantsN, maxChars)
		if len(issues) > 0 {
			lastErr = fmt.Errorf("pintext: invalid descriptions: %s", strings.Join(issues, ", "))
			continue
		}
		return clean, nil
	}
	return fallbackDescriptions(req), lastErr
}

func (g *Generator) doGemini(ctx context.Context, endpoint string, apiKey string, body geminiChatCompletionReq, out any) error {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", apiKey))

	resp, err := g.HTTPClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("pintext: gemini status=%d body=%s", resp.StatusCode, truncateBytes(respBody, 2048))
	}

	var parsed geminiChatCompletionResp
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		// Try to extract first valid JSON object if API returned multiple objects
		extracted := extractJSONObject(string(respBody))
		if extracted == "" {
			return fmt.Errorf("pintext: gemini parse failed: %w", err)
		}
		if err := json.Unmarshal([]byte(extracted), &parsed); err != nil {
			return fmt.Errorf("pintext: gemini parse failed after extraction: %w", err)
		}
	}
	if len(parsed.Choices) == 0 {
		return fmt.Errorf("pintext: gemini returned no choices: body=%s", truncateBytes(respBody, 2048))
	}

	contentStr, err := contentToString(parsed.Choices[0].Message.Content)
	if err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(contentStr), out); err != nil {
		extracted := extractJSONObject(contentStr)
		if extracted == "" {
			return err
		}
		return json.Unmarshal([]byte(extracted), out)
	}

	return nil
}

func fallbackTitles(req TitleRequest) []string {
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
		maxChars = 100
	}

	base := truncateChars(sanitizeText(req.Prompt), maxChars)
	if base == "" {
		base = "Идея для пина"
	}

	out := make([]string, 0, variantsN)
	for len(out) < variantsN {
		out = append(out, base)
	}
	return out
}

func fallbackDescriptions(req DescriptionRequest) []string {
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
		maxChars = 500
	}

	base := sanitizeText(req.Prompt)
	if base == "" {
		base = sanitizeText(req.Title)
	}
	base = truncateChars(base, maxChars)
	if base == "" {
		base = "Описание пина"
	}

	out := make([]string, 0, variantsN)
	for len(out) < variantsN {
		out = append(out, base)
	}
	return out
}

func buildTitleDeveloperInstructions(variantsN int, maxChars int) string {
	if variantsN <= 0 {
		variantsN = defaultVariants
	}
	if maxChars <= 0 {
		maxChars = 100
	}

	return fmt.Sprintf(
		"Ты генерируешь заголовки для Pinterest-пина.\n\n"+
			"Сделай %d вариантов.\n\n"+
			"Правила:\n"+
			"- Максимум %d символов.\n"+
			"- Без URL/ссылок.\n"+
			"- Без хэштегов.\n"+
			"- Без эмодзи.\n"+
			"- Используй ключевую фразу естественно в начале.\n"+
			"- Заголовок должен быть понятным и конкретным.\n\n"+
			"Выведи строго JSON по схеме: {\"titles\":[\"...\",\"...\",...]}.",
		variantsN,
		maxChars,
	)
}

func buildTitleUserContext(prompt string) string {
	return "Контекст (промпт для изображения):\n" + prompt
}

func buildDescriptionDeveloperInstructions(variantsN int, maxChars int) string {
	if variantsN <= 0 {
		variantsN = defaultVariants
	}
	if maxChars <= 0 {
		maxChars = 500
	}

	return fmt.Sprintf(
		"Ты генерируешь описания для Pinterest-пина.\n\n"+
			"Сделай %d вариантов.\n\n"+
			"Правила:\n"+
			"- Максимум %d символов.\n"+
			"- Без URL/ссылок.\n"+
			"- Без хэштегов.\n"+
			"- Коротко описывай пользу/суть и что внутри.\n"+
			"- Можно добавить мягкий CTA без ссылки (например: «Подробнее по ссылке»).\n"+
			"- Не дублируй ALT-текст; описание может быть более маркетинговым.\n\n"+
			"Выведи строго JSON по схеме: {\"descriptions\":[\"...\",\"...\",...]}.",
		variantsN,
		maxChars,
	)
}

func buildDescriptionUserContext(prompt string, title string) string {
	sb := strings.Builder{}
	if title != "" {
		sb.WriteString("Заголовок:\n")
		sb.WriteString(title)
		sb.WriteString("\n\n")
	}
	if prompt != "" {
		sb.WriteString("Промпт для изображения:\n")
		sb.WriteString(prompt)
	}
	return strings.TrimSpace(sb.String())
}

func sanitizeVariants(variants []string, want int, maxChars int) ([]string, []string) {
	var issues []string
	if want <= 0 {
		want = defaultVariants
	}
	if maxChars <= 0 {
		maxChars = 200
	}

	seen := map[string]struct{}{}
	clean := make([]string, 0, len(variants))

	for _, v := range variants {
		s := truncateChars(sanitizeText(v), maxChars)
		if s == "" {
			continue
		}
		key := strings.ToLower(s)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, s)
	}

	if len(clean) < want {
		issues = append(issues, "not_enough_variants")
		return clean, issues
	}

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
	if start < 0 {
		return ""
	}

	// Find matching closing brace by counting braces
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inString {
			escaped = true
			continue
		}
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return strings.TrimSpace(s[start : i+1])
			}
		}
	}
	return ""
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
