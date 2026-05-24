package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// AccountDeepData holds comprehensive Pinterest account data for deep analysis.
type AccountDeepData struct {
	Username       string
	AccountType    string
	BoardCount     int
	PinCount       int
	FollowerCount  int
	FollowingCount int
	BoardNames     []string
	BoardDetails   []BoardDetail
	TopPins        []PinDetail
}

// BoardDetail contains detailed board information.
type BoardDetail struct {
	Name        string
	Description string
	PinCount    int
}

// PinDetail contains detailed pin information.
type PinDetail struct {
	Title       string
	Description string
	SaveCount   int
}

// AccountAnalysisResult represents structured deep account analysis.
type AccountAnalysisResult struct {
	Score              int      `json:"score"`
	Strengths          []string `json:"strengths"`
	Weaknesses         []string `json:"weaknesses"`
	Recommendations    []string `json:"recommendations"`
	TopBoards          []string `json:"top_boards"`
	OptimalPostingTime string   `json:"optimal_posting_time,omitempty"`
	PrimaryCountry     string   `json:"primary_country,omitempty"`
	PrimaryLanguage    string   `json:"primary_language,omitempty"`
	Summary            string   `json:"summary"`
}

// PinterestTrendsResult represents Pinterest trends analysis.
type PinterestTrendsResult struct {
	TrendingTopics  []TrendTopic `json:"trending_topics"`
	RecommendedTags []string     `json:"recommended_tags"`
	ContentIdeas    []string     `json:"content_ideas"`
	TrendForecast   []string     `json:"trend_forecast"`
	Summary         string       `json:"summary"`
}

// TrendTopic represents a trending topic.
type TrendTopic struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Growth      string `json:"growth"`
}

// AnalyzeAccountDeep performs comprehensive Pinterest account analysis.
func (c *Client) AnalyzeAccountDeep(ctx context.Context, data AccountDeepData) (*AccountAnalysisResult, string, error) {
	boardsInfo := make([]string, 0, len(data.BoardDetails))
	for _, b := range data.BoardDetails {
		boardsInfo = append(boardsInfo, fmt.Sprintf("%s (%d пинов)", b.Name, b.PinCount))
	}

	pinsInfo := make([]string, 0, len(data.TopPins))
	for _, p := range data.TopPins {
		pinsInfo = append(pinsInfo, fmt.Sprintf("%s (сохранений: %d)", p.Title, p.SaveCount))
	}

	prompt := fmt.Sprintf(`Ты — эксперт по Pinterest маркетингу с 10+ лет опыта. Используй Google Search для актуальных данных о трендах и конкурентах.

ДАННЫЕ АККАУНТА:
- Юзернейм: @%s
- Тип: %s
- Досок: %d
- Пинов: %d
- Подписчиков: %d
- Подписок: %d
- Доски: %s
- Топ пины: %s

ЗАДАЧА: Проведи ГЛУБОКИЙ аудит аккаунта.

1. Найди через Google Search топовых конкурентов в этой нише на Pinterest
2. Сравни показатели аккаунта с конкурентами
3. Найди актуальные тренды в этой нише
4. Оцени качество контента, названий, описаний
5. Определи основную страну (primary_country, ISO 3166-1 alpha-2) и язык (primary_language, ISO 639-1) целевой аудитории на основе ниши, названий досок и контента

ФОРМАТ ОТВЕТА (строго JSON):
{
  "score": 72,
  "strengths": ["Сильная сторона 1", "Сильная сторона 2"],
  "weaknesses": ["Слабая сторона 1", "Слабая сторона 2"],
  "recommendations": ["Рекомендация 1", "Рекомендация 2", "Рекомендация 3"],
  "top_boards": ["Доска для фокуса 1", "Доска для фокуса 2"],
  "primary_country": "US",
  "primary_language": "en",
  "summary": "Краткое резюме анализа в 2-3 предложения"
}

Отвечай ТОЛЬКО валидным JSON, без markdown.`,
		data.Username,
		data.AccountType,
		data.BoardCount,
		data.PinCount,
		data.FollowerCount,
		data.FollowingCount,
		strings.Join(boardsInfo, "; "),
		strings.Join(pinsInfo, "; "),
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze account deep: %w", err)
	}

	// Try to parse JSON
	var result AccountAnalysisResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "account_deep_result", schemaAccountDeepResult())
	if err == nil {
		cleanNormalized := cleanJSONResponse(normalized)
		if err := json.Unmarshal([]byte(cleanNormalized), &result); err == nil {
			return &result, cleanNormalized, nil
		}
	}

	cleanContent := cleanJSONResponse(content)
	if err := json.Unmarshal([]byte(cleanContent), &result); err != nil {
		// Return raw content if JSON parsing fails
		return nil, cleanContent, nil
	}

	return &result, cleanContent, nil
}

// AnalyzePinterestTrends analyzes current Pinterest trends globally.
func (c *Client) AnalyzePinterestTrends(ctx context.Context) (*PinterestTrendsResult, string, error) {
	year := time.Now().Year()
	monthRu := russianMonth(time.Now().Month())
	monthEn := time.Now().Month().String()
	dateCtx := currentDateContext()

	prompt := fmt.Sprintf(`%s
Ты — аналитик трендов Pinterest. Используй Google Search для получения АКТУАЛЬНЫХ данных.

ЗАДАЧА: Найди и проанализируй ТЕКУЩИЕ тренды Pinterest (%s %d).

1. Используй Google Search: "Pinterest trends %d", "Pinterest Predicts %d", "viral Pinterest content %s %d"
2. Найди топ-20 трендовых тем/ниш прямо сейчас
3. Определи растущие категории
4. Спрогнозируй тренды на ближайший месяц

ФОРМАТ ОТВЕТА (строго JSON):
{
  "trending_topics": [
    {"name": "Название тренда", "description": "Описание", "growth": "+150%%"},
    {"name": "Тренд 2", "description": "Описание", "growth": "+80%%"}
  ],
  "recommended_tags": ["тег1", "тег2", "тег3", "тег4", "тег5"],
  "content_ideas": ["Идея 1", "Идея 2", "Идея 3"],
  "trend_forecast": ["Прогноз 1", "Прогноз 2"],
  "summary": "Краткое резюме трендов в 2-3 предложения"
}

Отвечай ТОЛЬКО валидным JSON. Данные должны быть РЕАЛЬНЫМИ и АКТУАЛЬНЫМИ.`,
		dateCtx,
		monthRu,
		year,
		year,
		year,
		monthEn,
		year,
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze pinterest trends: %w", err)
	}

	var result PinterestTrendsResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "pinterest_trends_result", schemaPinterestTrendsResult())
	if err == nil {
		cleanNormalized := cleanJSONResponse(normalized)
		if err := json.Unmarshal([]byte(cleanNormalized), &result); err == nil {
			return &result, cleanNormalized, nil
		}
	}

	cleanContent := cleanJSONResponse(content)
	if err := json.Unmarshal([]byte(cleanContent), &result); err != nil {
		return nil, cleanContent, nil
	}

	return &result, cleanContent, nil
}

// cleanJSONResponse removes markdown code blocks from JSON response.
func cleanJSONResponse(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return content
	}

	// Fast path: already valid JSON.
	if json.Valid([]byte(content)) {
		return content
	}

	// Try extracting JSON from markdown code blocks (even if the response has preface text).
	if extracted := extractJSONFromCodeBlocks(content); extracted != "" {
		extracted = strings.TrimSpace(extracted)
		if extracted != "" {
			return extracted
		}
	}

	// Fallback: try extracting the first JSON object/array from the text.
	if extracted := extractFirstJSONValue(content); extracted != "" {
		extracted = strings.TrimSpace(extracted)
		if extracted != "" {
			return extracted
		}
	}

	// Remove ```json prefix
	if strings.HasPrefix(content, "```json") {
		content = strings.TrimPrefix(content, "```json")
	} else if strings.HasPrefix(content, "```") {
		content = strings.TrimPrefix(content, "```")
	}

	// Remove ``` suffix
	if strings.HasSuffix(content, "```") {
		content = strings.TrimSuffix(content, "```")
	}

	return strings.TrimSpace(content)
}

func extractJSONFromCodeBlocks(text string) string {
	lower := strings.ToLower(text)

	start := 0
	for {
		idx := strings.Index(lower[start:], "```")
		if idx == -1 {
			return ""
		}
		idx += start

		// Code fence header line ends at the next newline.
		headerEnd := strings.IndexByte(text[idx:], '\n')
		var blockStart int
		if headerEnd == -1 {
			blockStart = idx + 3
		} else {
			blockStart = idx + headerEnd + 1
		}

		// Find closing fence.
		endIdx := strings.Index(lower[blockStart:], "```")
		var block string
		if endIdx == -1 {
			block = strings.TrimSpace(text[blockStart:])
			start = len(text)
		} else {
			endIdx += blockStart
			block = strings.TrimSpace(text[blockStart:endIdx])
			start = endIdx + 3
		}

		if block == "" {
			if start >= len(text) {
				return ""
			}
			continue
		}

		if json.Valid([]byte(block)) {
			return block
		}

		if extracted := extractFirstJSONValue(block); extracted != "" && json.Valid([]byte(extracted)) {
			return extracted
		}

		// Keep scanning other code blocks if present.
		if start >= len(text) {
			return ""
		}
	}
}

func extractFirstJSONValue(text string) string {
	openObj := strings.IndexByte(text, '{')
	openArr := strings.IndexByte(text, '[')

	start := -1
	open := byte(0)
	close := byte(0)

	switch {
	case openObj == -1 && openArr == -1:
		return ""
	case openObj == -1:
		start = openArr
		open = '['
		close = ']'
	case openArr == -1:
		start = openObj
		open = '{'
		close = '}'
	case openObj < openArr:
		start = openObj
		open = '{'
		close = '}'
	default:
		start = openArr
		open = '['
		close = ']'
	}

	return extractBalancedJSON(text[start:], open, close)
}

func extractBalancedJSON(s string, open, close byte) string {
	depth := 0
	inString := false
	escape := false

	for i := 0; i < len(s); i++ {
		ch := s[i]

		if escape {
			escape = false
			continue
		}

		if inString {
			if ch == '\\' {
				escape = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}

		switch ch {
		case '"':
			inString = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[:i+1]
			}
		}
	}

	return ""
}
