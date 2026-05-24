package alttext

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
	defaultMaxChars   = 500
	defaultModelChars = 450
	defaultTimeout    = 60 * time.Second
	defaultMaxRetries = 3
)

type ContentType string

const (
	ContentTypeImage ContentType = "image"
	ContentTypeVideo ContentType = "video"
)

type Request struct {
	ImageURL    string
	Prompt      string
	Title       string
	Description string
	ContentType ContentType
	ModelName   string
	BrandHandle string

	MaxChars   int
	MaxRetries int
}

type Generator struct {
	Endpoint     string
	HTTPClient   *http.Client
	GeminiClient *gemini.Client
}

func BuildAltText(req Request) string {
	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}
	brand := normalizeBrand(req.BrandHandle)

	prompt := sanitizePrompt(req.Prompt)
	title := sanitizeAuxText(req.Title)
	description := sanitizeAuxText(req.Description)

	base := ""
	switch {
	case description != "":
		base = description
	case prompt != "":
		base = prompt
	case title != "":
		base = title
	default:
		base = "Контент, созданный с помощью нейросети"
	}

	base = normalizeSpaces(base)
	base = stripLeadingBannedWords(base)
	base = truncateChars(base, maxChars)
	base = ensureBrandAtEnd(base, brand, maxChars)
	return normalizeSpaces(base)
}

func NewGenerator() *Generator {
	return &Generator{
		Endpoint: defaultEndpoint,
		HTTPClient: &http.Client{
			Timeout: defaultTimeout,
		},
	}
}

func (g *Generator) Generate(ctx context.Context, apiKey string, req Request) (string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return g.fallback(req), errors.New("alttext: api key is empty")
	}

	imageURL := strings.TrimSpace(req.ImageURL)
	if imageURL == "" {
		return g.fallback(req), errors.New("alttext: image url is empty")
	}

	endpoint := strings.TrimSpace(g.Endpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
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

	brand := normalizeBrand(req.BrandHandle)
	modelMaxChars := maxModelChars(maxChars, brand)

	prompt := sanitizePrompt(req.Prompt)
	title := sanitizeAuxText(req.Title)
	description := sanitizeAuxText(req.Description)
	modelName := sanitizeAuxText(req.ModelName)

	var lastErr error
	var lastAltBase string

	for attempt := 1; attempt <= maxRetries; attempt++ {
		var alt string
		var err error
		if g.GeminiClient != nil {
			devText := buildDeveloperInstructions(modelMaxChars)
			userText := buildUserContext(prompt, title, description, string(req.ContentType), modelName)
			if attempt > 1 {
				userText = buildRewriteContext(userText, lastAltBase, modelMaxChars)
			}
			alt, err = g.generateOnceWithGemini(ctx, imageURL, devText, userText)
		} else {
			alt, err = g.generateOnce(ctx, endpoint, apiKey, imageURL, prompt, title, description, string(req.ContentType), modelName, modelMaxChars, attempt, lastAltBase)
		}
		if err != nil {
			lastErr = err
			continue
		}

		altBase := normalizeSpaces(alt)
		altBase = stripTrailingAttribution(altBase)
		altBase = stripLeadingBannedWords(altBase)
		altFinal := ensureBrandAtEnd(altBase, brand, maxChars)

		issues := validate(altFinal, brand, maxChars)
		if len(issues) == 0 {
			return altFinal, nil
		}

		lastAltBase = altBase
		lastErr = fmt.Errorf("alttext: invalid alt text: %s", strings.Join(issues, ", "))
	}

	return g.fallback(req), lastErr
}

func (g *Generator) fallback(req Request) string {
	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}
	brand := normalizeBrand(req.BrandHandle)

	prompt := sanitizePrompt(req.Prompt)
	title := sanitizeAuxText(req.Title)
	description := sanitizeAuxText(req.Description)

	base := ""
	switch {
	case description != "":
		base = description
	case prompt != "":
		base = prompt
	case title != "":
		base = title
	default:
		base = "Контент, созданный с помощью нейросети"
	}
	base = normalizeSpaces(base)
	base = stripLeadingBannedWords(base)

	base = truncateChars(base, maxChars)
	base = ensureBrandAtEnd(base, brand, maxChars)
	base = normalizeSpaces(base)
	return base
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

func (g *Generator) generateOnceWithGemini(ctx context.Context, imageURL, developerText, userText string) (string, error) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"alt_text": map[string]any{"type": "string"},
		},
		"required":             []string{"alt_text"},
		"additionalProperties": false,
	}

	resp, err := g.GeminiClient.ChatMultimodal(ctx, developerText, userText, []string{imageURL}, gemini.ChatOptions{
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
		return "", err
	}

	var out struct {
		AltText string `json:"alt_text"`
	}
	if err := json.Unmarshal([]byte(resp), &out); err != nil {
		extracted := extractJSONObject(resp)
		if extracted != "" {
			if err := json.Unmarshal([]byte(extracted), &out); err == nil {
				return out.AltText, nil
			}
		}
		return resp, nil
	}
	return out.AltText, nil
}

func (g *Generator) generateOnce(
	ctx context.Context,
	endpoint string,
	apiKey string,
	imageURL string,
	prompt string,
	title string,
	description string,
	contentType string,
	modelName string,
	maxChars int,
	attempt int,
	prevAlt string,
) (string, error) {
	if g.HTTPClient == nil {
		g.HTTPClient = &http.Client{Timeout: defaultTimeout}
	}

	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"alt_text": map[string]any{
				"type": "string",
			},
		},
		"required":             []string{"alt_text"},
		"additionalProperties": false,
	}
	schemaBytes, err := json.Marshal(schema)
	if err != nil {
		return "", err
	}

	developerText := buildDeveloperInstructions(maxChars)
	userText := buildUserContext(prompt, title, description, contentType, modelName)
	if attempt > 1 {
		userText = buildRewriteContext(userText, prevAlt, maxChars)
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
				Role: "user",
				Content: []geminiContentPart{
					{Type: "text", Text: userText},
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

	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return "", err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", apiKey))

	resp, err := g.HTTPClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("alttext: gemini status=%d body=%s", resp.StatusCode, truncateBytes(respBody, 2048))
	}

	var parsed geminiChatCompletionResp
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("alttext: gemini parse failed: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf(
			"alttext: gemini returned no choices (status=%d attempt=%d): body=%s",
			resp.StatusCode,
			attempt,
			truncateBytes(respBody, 2048),
		)
	}

	contentRaw := parsed.Choices[0].Message.Content
	contentStr, err := contentToString(contentRaw)
	if err != nil {
		return "", err
	}

	var out struct {
		AltText string `json:"alt_text"`
	}
	if err := json.Unmarshal([]byte(contentStr), &out); err != nil {
		extracted := extractJSONObject(contentStr)
		if extracted != "" {
			if err := json.Unmarshal([]byte(extracted), &out); err == nil {
				return out.AltText, nil
			}
		}
		// Fallback: treat raw content as alt text.
		return contentStr, nil
	}

	return out.AltText, nil
}

func buildDeveloperInstructions(maxChars int) string {
	if maxChars <= 0 {
		maxChars = defaultModelChars
	}

	return fmt.Sprintf(
		"Ты пишешь SEO-оптимизированный ALT-текст для Pinterest на %d год.\n\n"+
			"Жесткие правила:\n"+
			"- Описывай визуал на изображении: объекты, цвета, материалы, текстуры, окружение, действия.\n"+
			"- Самое важное и ключевые слова — в первых 100–125 символах.\n"+
			"- Вставь 1–2 главных ключевых запроса естественно, без переспама.\n"+
			"- Максимум %d символов.\n"+
			"- Никаких хэштегов, никаких ссылок, никаких URL.\n"+
			"- Не начинай с «Изображение», «Картинка», «Фото».\n"+
			"- Если на изображении есть заметный текст, обязательно включи его дословно.\n"+
			"- Без CTA и без маркетинговых призывов; связный человекоориентированный текст.\n"+
			"- ALT и Description — разные поля: ALT описывает визуал.\n"+
			"- НЕ добавляй никакие подписи/атрибуции в конце: «Создано в …», «Сгенерено/Сгенерировано в …», «Generated in/by …», никакие @username.\n"+
			"- Постфикс будет добавлен автоматически.\n\n"+
			"Выведи строго JSON по схеме: {\"alt_text\":\"...\"}.",
		time.Now().Year(),
		maxChars,
	)
}

func buildUserContext(prompt, title, description, contentType, modelName string) string {
	sb := strings.Builder{}
	sb.WriteString("Контекст для ALT:\n")
	if modelName = strings.TrimSpace(modelName); modelName != "" {
		fmt.Fprintf(&sb, "- Нейросеть/модель: %s\n", modelName)
	}
	if contentType = strings.TrimSpace(contentType); contentType != "" {
		fmt.Fprintf(&sb, "- Тип контента: %s\n", contentType)
	}
	if title = strings.TrimSpace(title); title != "" {
		fmt.Fprintf(&sb, "- Заголовок пина (может совпадать с текстом на изображении): %s\n", title)
	}
	if description = strings.TrimSpace(description); description != "" {
		fmt.Fprintf(&sb, "- Описание пина (используй только если добавляет визуальные детали; игнорируй хэштеги/CTA): %s\n", description)
	}
	if prompt = strings.TrimSpace(prompt); prompt != "" {
		fmt.Fprintf(&sb, "- Prompt генерации (подсказка; если противоречит изображению — доверяй изображению): %s\n", prompt)
	}
	sb.WriteString("\nСоставь лучший ALT-текст по правилам.")
	return sb.String()
}

func buildRewriteContext(base, prevAlt string, maxChars int) string {
	if strings.TrimSpace(prevAlt) == "" {
		return base
	}
	return fmt.Sprintf(
		"%s\n\n"+
			"Перепиши ALT заново, исправив нарушения в предыдущем варианте.\n"+
			"Предыдущий ALT: %q\n\n"+
			"Напоминание: максимум %d символов, без ссылок/URL/хэштегов, не начинай с «Изображение/Картинка/Фото», важное в первых 125 символах. НЕ добавляй «Создано/Сгенерировано в …» и @username в конце.",
		base,
		prevAlt,
		maxChars,
	)
}

func contentToString(v any) (string, error) {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(stripCodeFences(t)), nil
	case []any:
		// Best-effort: join text parts if model returns structured content.
		var sb strings.Builder
		for _, item := range t {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			typ, _ := m["type"].(string)
			if typ == "text" {
				if txt, _ := m["text"].(string); txt != "" {
					if sb.Len() > 0 {
						sb.WriteString("\n")
					}
					sb.WriteString(txt)
				}
			}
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

func normalizeBrand(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "@")
	if s == "" {
		return ""
	}
	return "@" + s
}

var (
	urlLikeRe             = regexp.MustCompile(`(?i)\b(?:https?://|www\.)\S+`)
	telegramURLRe         = regexp.MustCompile(`(?i)\b(?:t\.me/|telegram\.me/)\S+`)
	hashtagRe             = regexp.MustCompile(`(?m)(?:^|\s)#[^\s#]+`)
	multiSpaceRe          = regexp.MustCompile(`\s+`)
	leadingBannedRe       = regexp.MustCompile(`(?i)^(изображение|картинка|фото|фотография)\b[\s:,-]*`)
	trailingAttributionRe = regexp.MustCompile(`(?i)\b(?:создано|сгенер(?:ено|ировано)|generated)\s+(?:в|in|by)\b(?:\s+(?:боте|ботом|bot))?(?:\s+@[\pL\pN_]+)?\s*$`)
)

func sanitizePrompt(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = urlLikeRe.ReplaceAllString(s, "")
	s = telegramURLRe.ReplaceAllString(s, "")
	s = hashtagRe.ReplaceAllString(s, "")
	s = multiSpaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return s
}

func sanitizeAuxText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = urlLikeRe.ReplaceAllString(s, "")
	s = telegramURLRe.ReplaceAllString(s, "")
	s = hashtagRe.ReplaceAllString(s, "")
	s = multiSpaceRe.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return s
}

func normalizeSpaces(s string) string {
	s = multiSpaceRe.ReplaceAllString(strings.TrimSpace(s), " ")
	return strings.TrimSpace(s)
}

func stripLeadingBannedWords(s string) string {
	s = strings.TrimSpace(s)
	s = leadingBannedRe.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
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

func ensureBrandAtEnd(alt, brand string, maxChars int) string {
	alt = strings.TrimSpace(alt)
	alt = stripLeadingBannedWords(alt)
	alt = stripTrailingAttribution(alt)

	brand = normalizeBrand(brand)
	if brand == "" {
		return truncateChars(alt, maxChars)
	}

	// Remove any existing brand tag to avoid duplicates.
	createdInRe := regexp.MustCompile(`(?i)\b(?:создано|сгенер(?:ено|ировано))\s+в\s+` + regexp.QuoteMeta(brand) + `\b`)
	alt = createdInRe.ReplaceAllString(alt, "")
	alt = strings.ReplaceAll(alt, brand, "")
	alt = normalizeSpaces(alt)
	alt = strings.TrimRight(alt, " .,:;—-")
	alt = normalizeSpaces(alt)

	alt = stripTrailingAttribution(alt)

	suffix := fmt.Sprintf(" Создано в %s", brand)
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}

	// Ensure we can append suffix.
	available := maxChars - utf8.RuneCountInString(suffix)
	if available < 0 {
		available = 0
	}
	alt = truncateChars(alt, available)
	alt = strings.TrimRight(alt, " .,:;—-")
	alt = normalizeSpaces(alt)

	if alt == "" {
		return strings.TrimSpace(suffix)
	}
	return normalizeSpaces(alt + suffix)
}

func maxModelChars(totalMaxChars int, brand string) int {
	if totalMaxChars <= 0 {
		totalMaxChars = defaultMaxChars
	}
	brand = normalizeBrand(brand)

	suffix := ""
	if brand != "" {
		suffix = fmt.Sprintf(" Создано в %s", brand)
	}

	available := totalMaxChars - utf8.RuneCountInString(suffix)
	if available < 1 {
		available = 1
	}
	if available > defaultModelChars {
		return defaultModelChars
	}
	return available
}

func stripTrailingAttribution(s string) string {
	s = normalizeSpaces(s)
	for {
		trimmed := strings.TrimRight(s, " .,:;—-")
		trimmed = normalizeSpaces(trimmed)
		if trimmed == "" {
			return ""
		}
		if !trailingAttributionRe.MatchString(trimmed) {
			return trimmed
		}
		s = trailingAttributionRe.ReplaceAllString(trimmed, "")
		s = normalizeSpaces(s)
	}
}

func validate(alt, brand string, maxChars int) []string {
	var issues []string
	alt = strings.TrimSpace(alt)
	if alt == "" {
		return []string{"empty"}
	}

	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}
	if utf8.RuneCountInString(alt) > maxChars {
		issues = append(issues, "too_long")
	}

	lower := strings.ToLower(strings.TrimSpace(alt))
	if leadingBannedRe.MatchString(lower) {
		issues = append(issues, "starts_with_banned_word")
	}
	if urlLikeRe.MatchString(alt) || telegramURLRe.MatchString(alt) || strings.Contains(lower, "t.me/") {
		issues = append(issues, "contains_url")
	}
	if strings.Contains(alt, "#") {
		issues = append(issues, "contains_hashtag")
	}

	brand = normalizeBrand(brand)
	if brand != "" && !strings.Contains(alt, brand) {
		issues = append(issues, "missing_brand")
	}

	return issues
}
