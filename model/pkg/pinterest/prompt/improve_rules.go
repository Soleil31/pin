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
	"unicode/utf8"

	"thesis/pkg/gemini"
)

const (
	defaultRulesVariants = 3
	defaultRulesMaxChars = 600
)

type RulesRequest struct {
	// Optional context (what the image is about).
	Prompt string

	// Current rules/style draft.
	Rules string

	Variants int
	MaxChars int

	// Optional context.
	Goal      string
	ModelName string

	MaxRetries int
}

func (g *Generator) ImproveRules(ctx context.Context, apiKey string, req RulesRequest) ([]string, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return fallbackRules(req), errors.New("prompt: api key is empty")
	}

	prompt := sanitizeText(req.Prompt)
	rules := sanitizeTextKeepNewlines(req.Rules)
	goal := sanitizeText(req.Goal)
	modelName := sanitizeText(req.ModelName)
	if prompt == "" && rules == "" && goal == "" && modelName == "" {
		return fallbackRules(req), errors.New("prompt: rules: input is empty")
	}

	endpoint := strings.TrimSpace(g.Endpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
	}

	variantsN := req.Variants
	if variantsN <= 0 {
		variantsN = defaultRulesVariants
	}
	if variantsN < 1 {
		variantsN = 1
	}
	if variantsN > 5 {
		variantsN = 5
	}

	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = defaultRulesMaxChars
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
	} else if g.HTTPClient.Timeout == 0 {
		g.HTTPClient.Timeout = defaultTimeout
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
		return fallbackRules(req), err
	}

	developerText := buildRulesDeveloperInstructions(variantsN, maxChars)
	userText := buildRulesUserContext(prompt, rules, goal, modelName)

	// SDK path.
	if g.GeminiClient != nil {
		msgs := []gemini.Message{
			{Role: "developer", Content: developerText},
			{Role: "user", Content: userText},
		}
		var lastErr error
		for attempt := 1; attempt <= maxRetries; attempt++ {
			_ = attempt
			resp, err := g.GeminiClient.ChatWithMessages(ctx, msgs, gemini.ChatOptions{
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
			clean, issues := sanitizeRuleVariants(out.Variants, variantsN, maxChars)
			if len(issues) > 0 {
				lastErr = fmt.Errorf("prompt: rules: invalid variants: %s", strings.Join(issues, ", "))
				continue
			}
			return clean, nil
		}
		return fallbackRules(req), lastErr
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
		return fallbackRules(req), err
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return fallbackRules(req), err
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
			lastErr = fmt.Errorf("prompt: rules: gemini status=%d body=%s", resp.StatusCode, truncateBytes(respBody, 2048))
			continue
		}

		var parsed geminiChatCompletionResp
		if err := json.Unmarshal(respBody, &parsed); err != nil {
			lastErr = fmt.Errorf("prompt: rules: gemini parse failed: %w", err)
			continue
		}
		if len(parsed.Choices) == 0 {
			lastErr = fmt.Errorf("prompt: rules: gemini returned no choices, body=%s", truncateBytes(respBody, 2048))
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

		clean, issues := sanitizeRuleVariants(out.Variants, variantsN, maxChars)
		if len(issues) > 0 {
			lastErr = fmt.Errorf("prompt: rules: invalid variants: %s", strings.Join(issues, ", "))
			continue
		}

		return clean, nil
	}

	return fallbackRules(req), lastErr
}

func fallbackRules(req RulesRequest) []string {
	variantsN := req.Variants
	if variantsN <= 0 {
		variantsN = defaultRulesVariants
	}
	if variantsN < 1 {
		variantsN = 1
	}
	if variantsN > 5 {
		variantsN = 5
	}

	maxChars := req.MaxChars
	if maxChars <= 0 {
		maxChars = defaultRulesMaxChars
	}

	base := sanitizeTextKeepNewlines(req.Rules)
	base = truncateChars(base, maxChars)

	defaultVariants := []string{
		"минимализм, светлый фон, мягкий свет, чистая композиция\nкрупная читаемая типографика, высокий контраст, аккуратные отступы\nбез логотипов, без водяных знаков, без артефактов",
		"яркий журнальный стиль, контрастная палитра с 1–2 акцентными цветами\nдинамичная композиция, крупные заголовки, чёткие формы и отступы\nчистые края, без шума, без артефактов, без логотипов и водяных знаков",
		"уютная пастельная эстетика, тёплый свет, мягкие тени\nлегкая текстура фона, воздух и баланс, аккуратная типографика\nнатуральные цвета, высокая читаемость, без артефактов, без брендов/логотипов",
		"premium minimal, монохром + один акцент, ровные поля\nрезкая, но чистая типографика, строгая сетка, идеальная читабельность\nбез шумов и артефактов, без логотипов/водяных знаков, чистый фон",
		"натуральный lifestyle, мягкий дневной свет, лёгкое боке\nвоздух и простота, аккуратные подписи, приятная палитра\nникаких брендов/логотипов, без артефактов, без кислотных цветов",
	}

	addOns := []string{
		"палитра: пастель + нейтральные тона; акцент 1 цвет\nсвет: мягкий рассеянный; тени лёгкие; без пересветов",
		"палитра: контрастная; акцентные цвета\nкомпозиция: диагонали/блоки; крупный заголовок; строгая сетка",
		"палитра: монохром + 1 акцент\nстиль: чистый, минималистичный; много воздуха; ровные поля",
		"типографика: 1–2 шрифта; высокий контраст; заголовок 4–7 слов\nфон: простой; не перегружать деталями; оставить место под текст",
		"цвет: тёплая натуральная палитра; мягкие градиенты\nдетали: лёгкая текстура; аккуратные формы; без визуального шума",
	}

	out := make([]string, 0, variantsN)
	for i := 0; i < variantsN; i++ {
		var candidate string
		if base == "" {
			candidate = defaultVariants[i%len(defaultVariants)]
		} else if i == 0 {
			candidate = base
		} else {
			addOn := addOns[(i-1)%len(addOns)]
			baseMaxChars := maxChars - 1 - utf8.RuneCountInString(addOn)
			if baseMaxChars < 0 {
				baseMaxChars = 0
			}
			candidate = strings.TrimSpace(truncateChars(base, baseMaxChars) + "\n" + addOn)
		}
		out = append(out, truncateChars(candidate, maxChars))
	}
	return out
}

func buildRulesDeveloperInstructions(variantsN int, maxChars int) string {
	if variantsN <= 0 {
		variantsN = defaultRulesVariants
	}
	if maxChars <= 0 {
		maxChars = defaultRulesMaxChars
	}

	return fmt.Sprintf(
		"Ты улучшаешь «Правила/стиль» (набор ограничений и требований к визуалу) для генерации изображения/видео.\n\n"+
			"Сделай %d вариантов правил.\n\n"+
			"Правила:\n"+
			"- Пиши на том же языке, что и вход.\n"+
			"- Это НЕ промпт-сюжет: не описывай объект/сюжет/фон заново, только стиль/ограничения и требования.\n"+
			"- Варианты должны заметно отличаться друг от друга (палитра/свет/композиция/типографика/настроение); не повторяй одни и те же формулировки.\n"+
			"- Можно использовать переносы строк, чтобы правила были читабельными.\n"+
			"- Не добавляй URL/ссылки, хэштеги, @упоминания.\n"+
			"- Учитывай типографику и читаемость текста, если текст уместен.\n"+
			"- Сохраняй запреты и важные ограничения из текущих правил.\n"+
			"- Каждый вариант: не более %d символов.\n\n"+
			"Выведи строго JSON по схеме: {\"variants\":[\"...\",\"...\",...]}.",
		variantsN,
		maxChars,
	)
}

func buildRulesUserContext(prompt, rules, goal, modelName string) string {
	sb := strings.Builder{}
	sb.WriteString("Сформируй правила/стиль для генерации визуала.\n")

	if prompt = sanitizeText(prompt); prompt != "" {
		sb.WriteString("\nКонтекст (о чём визуал):\n")
		sb.WriteString(prompt)
		sb.WriteString("\n")
	}
	if rules = sanitizeTextKeepNewlines(rules); rules != "" {
		sb.WriteString("\nТекущие правила (черновик):\n")
		sb.WriteString(rules)
		sb.WriteString("\n")
	}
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

var (
	inlineSpaceRe  = regexp.MustCompile(`[ \t]+`)
	multiNewlineRe = regexp.MustCompile(`\n{3,}`)
)

func sanitizeTextKeepNewlines(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = urlLikeRe.ReplaceAllString(s, "")
	s = telegramURLRe.ReplaceAllString(s, "")
	s = hashtagRe.ReplaceAllString(s, "")

	lines := strings.Split(s, "\n")
	for i := range lines {
		line := strings.TrimSpace(lines[i])
		line = inlineSpaceRe.ReplaceAllString(line, " ")
		lines[i] = strings.TrimSpace(line)
	}

	s = strings.Join(lines, "\n")
	s = multiNewlineRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

func sanitizeRuleVariants(variants []string, want int, maxChars int) ([]string, []string) {
	var issues []string
	if want <= 0 {
		want = defaultRulesVariants
	}
	if maxChars <= 0 {
		maxChars = defaultRulesMaxChars
	}

	clean := make([]string, 0, len(variants))
	for _, v := range variants {
		s := truncateChars(sanitizeTextKeepNewlines(v), maxChars)
		if s == "" {
			continue
		}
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

	seen := make(map[string]int, len(clean))
	for i, v := range clean {
		key := strings.ToLower(v)
		if prev, ok := seen[key]; ok {
			issues = append(issues, fmt.Sprintf("duplicate_variant_%d_%d", prev+1, i+1))
			continue
		}
		seen[key] = i
	}

	if len(issues) > 0 {
		return clean, issues
	}
	return clean, nil
}
