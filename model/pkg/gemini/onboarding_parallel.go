package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"thesis/internal/model"
)

// OnboardingAccountContext holds account data for all parallel analyses.
type OnboardingAccountContext struct {
	Username       string
	AccountType    string
	BoardCount     int
	PinCount       int
	FollowerCount  int
	FollowingCount int
	BoardNames     []string
	SamplePins     []PinDetail
	DetectedNiche  string
}

// currentDateContext returns the current date in Russian format for prompts.
func currentDateContext() string {
	now := time.Now()
	return fmt.Sprintf("Сегодня %s %d года.", russianMonth(now.Month()), now.Year())
}

// russianMonth returns the Russian month name in nominative case.
func russianMonth(m time.Month) string {
	months := map[time.Month]string{
		time.January:   "январь",
		time.February:  "февраль",
		time.March:     "март",
		time.April:     "апрель",
		time.May:       "май",
		time.June:      "июнь",
		time.July:      "июль",
		time.August:    "август",
		time.September: "сентябрь",
		time.October:   "октябрь",
		time.November:  "ноябрь",
		time.December:  "декабрь",
	}
	return months[m]
}

// russianMonthGenitive returns the Russian month name in genitive case.
func russianMonthGenitive(m time.Month) string {
	months := map[time.Month]string{
		time.January:   "января",
		time.February:  "февраля",
		time.March:     "марта",
		time.April:     "апреля",
		time.May:       "мая",
		time.June:      "июня",
		time.July:      "июля",
		time.August:    "августа",
		time.September: "сентября",
		time.October:   "октября",
		time.November:  "ноября",
		time.December:  "декабря",
	}
	return months[m]
}

// russianDayOfWeek returns the Russian day of week name.
func russianDayOfWeek(day time.Weekday) string {
	days := map[time.Weekday]string{
		time.Monday:    "понедельник",
		time.Tuesday:   "вторник",
		time.Wednesday: "среда",
		time.Thursday:  "четверг",
		time.Friday:    "пятница",
		time.Saturday:  "суббота",
		time.Sunday:    "воскресенье",
	}
	return days[day]
}

// DetectNicheFromAccount detects niche from board names and pin titles.
func (c *Client) DetectNicheFromAccount(ctx context.Context, boardNames []string, pinTitles []string) (string, error) {
	prompt := fmt.Sprintf(`Определи нишу Pinterest аккаунта одним словом или короткой фразой на английском.

Доски: %s
Примеры пинов: %s

Ответь ТОЛЬКО одной короткой фразой на английском (например: "home decor", "fitness", "recipes", "travel photography", "fashion", "art").
Без пояснений, только ниша.`,
		strings.Join(boardNames, ", "),
		strings.Join(pinTitles, ", "),
	)

	return c.Chat(ctx, prompt, ChatOptions{
		UseGoogleSearch: false,
		ReasoningEffort: "low",
		IncludeThoughts: false,
	})
}

// AnalyzeOnboardingTrends analyzes current Pinterest trends for the niche.
func (c *Client) AnalyzeOnboardingTrends(ctx context.Context, data OnboardingAccountContext) (*model.OnboardingTrendsResult, string, error) {
	dateCtx := currentDateContext()

	prompt := fmt.Sprintf(`%s
Ты — эксперт по трендам Pinterest. ОБЯЗАТЕЛЬНО используй Google Search для актуальных данных.

ДАННЫЕ АККАУНТА:
- Ниша: %s
- Подписчиков: %d
- Доски: %s

ЗАДАЧА: Найди АКТУАЛЬНЫЕ тренды Pinterest, которые подходят этому аккаунту.

1. Google Search: "Pinterest trends %d %s", "viral Pinterest %s %s"
2. Найди 5-10 трендов, релевантных для этой ниши
3. Определи ключевые слова из трендов
4. Дай рекомендации по использованию трендов

ФОРМАТ ОТВЕТА (строго JSON):
{
  "current_trends": [
    {"name": "Название тренда", "description": "Краткое описание", "growth": "+150%%"}
  ],
  "matching_trends": ["Тренд подходящий для аккаунта 1", "Тренд 2", "Тренд 3"],
  "trend_keywords": ["ключ1", "ключ2", "ключ3", "ключ4", "ключ5"],
  "recommendations": ["Как использовать тренд 1", "Рекомендация 2"],
  "summary": "Краткое резюме в 1-2 предложения"
}

Отвечай ТОЛЬКО валидным JSON.`,
		dateCtx,
		data.DetectedNiche,
		data.FollowerCount,
		strings.Join(data.BoardNames, ", "),
		time.Now().Year(),
		data.DetectedNiche,
		data.DetectedNiche,
		russianMonth(time.Now().Month()),
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze onboarding trends: %w", err)
	}

	var result model.OnboardingTrendsResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "onboarding_trends_result", schemaOnboardingTrendsResult())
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

// AnalyzeOnboardingStats analyzes account statistics against benchmarks.
func (c *Client) AnalyzeOnboardingStats(ctx context.Context, data OnboardingAccountContext) (*model.OnboardingStatsResult, string, error) {
	dateCtx := currentDateContext()

	prompt := fmt.Sprintf(`%s
Ты — аналитик Pinterest. Используй Google Search для бенчмарков.

СТАТИСТИКА АККАУНТА @%s:
- Тип: %s
- Досок: %d
- Пинов: %d
- Подписчиков: %d
- Подписок: %d

ЗАДАЧА: Проанализируй метрики и найди проблемы.

1. Google Search: "Pinterest average engagement rate %d", "Pinterest %s benchmarks %d"
2. Сравни с средними показателями в нише
3. Найди слабые метрики
4. Дай конкретные действия для улучшения

ФОРМАТ ОТВЕТА (строго JSON):
{
  "overall_score": 65,
  "engagement_rate": "2.5%% (ниже среднего)",
  "growth_trend": "стагнация | рост | падение",
  "weak_metrics": ["Мало пинов", "Низкая частота публикаций"],
  "strong_metrics": ["Хорошее оформление", "Активная ниша"],
  "improvement_actions": ["Действие 1", "Действие 2", "Действие 3"],
  "summary": "Резюме в 1-2 предложения"
}

Отвечай ТОЛЬКО валидным JSON.`,
		dateCtx,
		data.Username,
		data.AccountType,
		data.BoardCount,
		data.PinCount,
		data.FollowerCount,
		data.FollowingCount,
		time.Now().Year(),
		data.DetectedNiche,
		time.Now().Year(),
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze onboarding stats: %w", err)
	}

	var result model.OnboardingStatsResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "onboarding_stats_result", schemaOnboardingStatsResult())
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

// AnalyzeOnboardingSEO analyzes SEO optimization of pins.
func (c *Client) AnalyzeOnboardingSEO(ctx context.Context, data OnboardingAccountContext) (*model.OnboardingSEOResult, string, error) {
	dateCtx := currentDateContext()

	pinsInfo := make([]string, 0)
	for _, p := range data.SamplePins {
		if p.Title != "" {
			desc := p.Description
			if len(desc) > 100 {
				desc = desc[:100] + "..."
			}
			pinsInfo = append(pinsInfo, fmt.Sprintf("Title: %s | Desc: %s", p.Title, desc))
		}
	}
	if len(pinsInfo) == 0 {
		pinsInfo = append(pinsInfo, "Нет примеров пинов")
	}

	prompt := fmt.Sprintf(`%s
Ты — SEO эксперт Pinterest. Используй Google Search.

НИША: %s
ПРИМЕРЫ ПИНОВ:
%s

ЗАДАЧА: Проанализируй SEO пинов и дай рекомендации.

1. Google Search: "Pinterest SEO keywords %s %d", "best Pinterest titles %s"
2. Оцени качество заголовков и описаний (0-100)
3. Найди недостающие ключевые слова
4. Дай шаблоны оптимальных заголовков и описаний

ФОРМАТ ОТВЕТА (строго JSON):
{
  "title_score": 45,
  "description_score": 30,
  "keyword_gaps": ["пропущенное ключевое слово 1", "ключ2", "ключ3"],
  "optimal_keywords": ["лучший ключ1", "ключ2", "ключ3", "ключ4", "ключ5"],
  "title_templates": ["Шаблон заголовка 1 | keyword", "Шаблон 2 с {keyword}"],
  "desc_templates": ["Шаблон описания с keyword и CTA", "Шаблон 2"],
  "summary": "Резюме в 1-2 предложения"
}

Отвечай ТОЛЬКО валидным JSON.`,
		dateCtx,
		data.DetectedNiche,
		strings.Join(pinsInfo, "\n"),
		data.DetectedNiche,
		time.Now().Year(),
		data.DetectedNiche,
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze onboarding seo: %w", err)
	}

	var result model.OnboardingSEOResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "onboarding_seo_result", schemaOnboardingSEOResult())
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

// AnalyzeOnboardingContent analyzes content strategy.
func (c *Client) AnalyzeOnboardingContent(ctx context.Context, data OnboardingAccountContext) (*model.OnboardingContentResult, string, error) {
	dateCtx := currentDateContext()

	prompt := fmt.Sprintf(`%s
Ты — контент-стратег Pinterest. Используй Google Search.

НИША: %s
АККАУНТ: @%s (%d досок, %d пинов, %d подписчиков)

ЗАДАЧА: Создай контент-стратегию.

1. Google Search: "Pinterest content strategy %s %d", "viral Pinterest content types %s"
2. Определи типы контента для ниши
3. Найди вирусные паттерны
4. Составь контент-календарь на неделю
5. ВАЖНО: Создай промпт для AI-генерации изображения в этой нише

ФОРМАТ ОТВЕТА (строго JSON):
{
  "content_types": ["Инфографика", "Пошаговые гайды", "Списки", "До/После"],
  "viral_patterns": ["Паттерн 1 который работает", "Паттерн 2"],
  "content_calendar": ["Пн: тип контента и тема", "Вт: тип", "Ср: тип", "Чт: тип", "Пт: тип", "Сб: тип", "Вс: тип"],
  "image_styles": ["Стиль изображений 1", "Стиль 2"],
  "posting_frequency": "3-5 пинов в день",
  "summary": "Резюме в 1-2 предложения"
}

Отвечай ТОЛЬКО валидным JSON.`,
		dateCtx,
		data.DetectedNiche,
		data.Username,
		data.BoardCount,
		data.PinCount,
		data.FollowerCount,
		data.DetectedNiche,
		time.Now().Year(),
		data.DetectedNiche,
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze onboarding content: %w", err)
	}

	var result model.OnboardingContentResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "onboarding_content_result", schemaOnboardingContentResult())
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

// AnalyzeOnboardingCompetitor analyzes competitors.
func (c *Client) AnalyzeOnboardingCompetitor(ctx context.Context, data OnboardingAccountContext) (*model.OnboardingCompetitorResult, string, error) {
	dateCtx := currentDateContext()

	prompt := fmt.Sprintf(`%s
Ты — конкурентный аналитик Pinterest. Используй Google Search.

НИША: %s
АККАУНТ: @%s (%d подписчиков)

ЗАДАЧА: Найди и проанализируй конкурентов.

1. Google Search: "top Pinterest accounts %s %d", "best %s Pinterest creators"
2. Найди 3-5 топовых конкурентов
3. Определи их сильные стороны
4. Найди gaps - что они НЕ делают
5. Дай советы по дифференциации

ФОРМАТ ОТВЕТА (строго JSON):
{
  "top_competitors": [
    {"name": "@competitor1", "followers": "100K", "description": "Чем силен, что делает хорошо"}
  ],
  "competitor_gaps": ["Что не делают конкуренты 1", "Gap 2", "Gap 3"],
  "winning_strategies": ["Их успешная стратегия 1", "Стратегия 2"],
  "differentiation_tips": ["Как выделиться 1", "Совет 2", "Совет 3"],
  "summary": "Резюме в 1-2 предложения"
}

Отвечай ТОЛЬКО валидным JSON.`,
		dateCtx,
		data.DetectedNiche,
		data.Username,
		data.FollowerCount,
		data.DetectedNiche,
		time.Now().Year(),
		data.DetectedNiche,
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze onboarding competitor: %w", err)
	}

	var result model.OnboardingCompetitorResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "onboarding_competitor_result", schemaOnboardingCompetitorResult())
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

// AnalyzeOnboardingAudience analyzes target audience.
func (c *Client) AnalyzeOnboardingAudience(ctx context.Context, data OnboardingAccountContext) (*model.OnboardingAudienceResult, string, error) {
	dateCtx := currentDateContext()

	prompt := fmt.Sprintf(`%s
Ты — эксперт по анализу аудитории Pinterest. Используй Google Search.

ДАННЫЕ АККАУНТА:
- Ниша: %s
- Подписчиков: %d
- Доски: %s

ЗАДАЧА: Проанализируй целевую аудиторию этого аккаунта.

1. Google Search: "Pinterest %s audience demographics %d", "%s Pinterest user behavior"
2. Определи портрет целевой аудитории
3. Определи основные страны и регионы аудитории
4. Выяви болевые точки и триггеры

ФОРМАТ ОТВЕТА (строго JSON):
{
  "primary_audience": {
    "age_range": "25-34",
    "gender_split": "70%% женщины, 30%% мужчины",
    "locations": ["США", "Европа", "СНГ"],
    "interests": ["интерес1", "интерес2", "интерес3"]
  },
  "audience_behavior": {
    "peak_activity_times": ["14:00-16:00 EST", "20:00-22:00 EST"],
    "preferred_content_types": ["инфографика", "гайды", "списки"],
    "engagement_patterns": ["сохраняют больше чем лайкают", "активны в выходные"]
  },
  "audience_pain_points": ["проблема аудитории 1", "проблема 2"],
  "content_triggers": ["сезонность", "праздники", "тренды"],
  "recommendations": ["рекомендация по работе с аудиторией 1", "рекомендация 2"],
  "summary": "Резюме в 1-2 предложения"
}

Отвечай ТОЛЬКО валидным JSON.`,
		dateCtx,
		data.DetectedNiche,
		data.FollowerCount,
		strings.Join(data.BoardNames, ", "),
		data.DetectedNiche,
		time.Now().Year(),
		data.DetectedNiche,
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze onboarding audience: %w", err)
	}

	var result model.OnboardingAudienceResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "onboarding_audience_result", schemaOnboardingAudienceResult())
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

// AnalyzeOnboardingCampaignPlan creates a detailed campaign plan.
func (c *Client) AnalyzeOnboardingCampaignPlan(ctx context.Context, data OnboardingAccountContext) (*model.CampaignPlanResult, string, error) {
	dateCtx := currentDateContext()

	prompt := fmt.Sprintf(`%s
Ты — эксперт по Pinterest маркетингу и AI-генерации контента.

ДАННЫЕ АККАУНТА:
- Ниша: %s
- Подписчиков: %d
- Досок: %d
- Пинов: %d
- Доски: %s

ДОСТУПНЫЕ ПРОВАЙДЕРЫ ДЛЯ ГЕНЕРАЦИИ:

=== ИЗОБРАЖЕНИЯ (рекомендуются для большинства кампаний) ===

1. nanobanana_standard — Google Gemini 2.5 Flash Image
   - Быстрая генерация изображений (1-2 сек)
   - Разрешение до 2K, хорошая передача текста на изображениях
   - Идеален для: инфографики, цитаты, списки, простые визуалы
   - Промпт: описывай сцену, стиль, цвета, композицию на английском

2. nanobanana_pro — Google Gemini 3 Pro Image
   - Премиум качество, разрешение до 4K
   - Отличная консистентность персонажей между кадрами
   - Идеален для: серии изображений с одним персонажем, сторителлинг
   - Промпт: детальное описание сцены, освещения, стиля

3. nanobanana2 — NanoBanana 2
   - Переменное разрешение (1K/2K/4K)
   - Google Search — генерация на основе актуальных данных из поиска
   - Идеален для: контент требующий актуальных данных, новости, тренды
   - Промпт: описывай сцену и стиль как обычно

4. seedream — ByteDance Seedream 4.0
   - Лучшее качество текста/типографики среди всех моделей
   - Нативное 4K, очень быстрая генерация (~1.8 сек)
   - Идеален для: постеры, диаграммы, логотипы, вертикальные пины 2:3
   - Промпт: описывай стиль, композицию, текст который должен быть на изображении

=== ВИДЕО (только для динамичного контента) ===

5. sora — OpenAI Sora 2
   - Генерация видео 15-25 секунд из текста или фото
   - Разрешение 1080p, есть генерация звука
   - Идеален для: рецепты, DIY туториалы, travel, динамичные сцены
   - Промпт: описывай действие, движение камеры, атмосферу
   - ОГРАНИЧЕНИЯ: нельзя реальных людей, водяной знак на видео

6. veo — Google Veo 3
   - Премиум видео 4-8 секунд, можно продлевать до 1+ минуты
   - Разрешение до 4K, очень реалистичное (78%% оценивают как реальное)
   - Идеален для: кинематографичный контент, продуктовые видео, атмосферные сцены
   - Промпт: описывай движение камеры (dolly, tracking), физику (вода, ткань)

7. kling — Kling 2.6 Motion Control
   ⚠️ НЕ РЕКОМЕНДУЕТСЯ ДЛЯ АВТОМАТИЧЕСКИХ КАМПАНИЙ!
   - Требует ЗАРАНЕЕ подготовленные материалы от пользователя:
     а) Фото персонажа (full-body или half-body, видны руки/ноги, НЕ портрет)
     б) Видео-референс с движением (3-30 сек, танец/жесты/речь)
   - Переносит движение из видео на фото персонажа
   - Используй ТОЛЬКО если пользователь явно хочет Motion Control и готов загрузить материалы

=== КАРУСЕЛИ (Pinterest Carousel Pins) ===
- Карусель = пин с 2-5 изображениями, которые пользователь листает свайпом
- РЕКОМЕНДУЙ карусели для: туториалов по шагам, сравнений до/после, подборок товаров, рецептов
- НЕ рекомендуй карусели для: одиночных вдохновляющих изображений, цитат, простых фото
- use_carousel: true = все сгенерированные изображения объединяются в один пин-карусель
- use_carousel: false = каждое изображение публикуется отдельным пином

=== НАСТРОЙКИ ПРОВАЙДЕРОВ (provider_config) ===
- nanobanana_standard/nanobanana_pro: aspect_ratio (auto, 1:1, 3:4, 9:16, 4:3, 16:9). Pinterest рекомендует 3:4.
- nanobanana2: aspect_ratio (auto, 1:1, 3:4, 9:16, 4:3, 16:9). Pinterest рекомендует 3:4.
- seedream: version (4.5 или 5), aspect_ratio (1:1, 3:4, 2:3, 9:16, 4:3, 3:2, 16:9). Pinterest рекомендует 2:3.
- sora: aspect_ratio (portrait или landscape), duration (10 или 15 секунд).
- veo: model (veo3 — качество 239 монет, veo3_fast — быстрая 59 монет).

ЗАДАЧА: Создай КОНКРЕТНЫЙ план из 2-3 кампаний для этого аккаунта.

ВАЖНО про расписание (schedule):
- НЕ указывай window_start / window_end — система определит окно публикации автоматически по таймзоне аудитории
- Определи primary_country (ISO 3166-1 alpha-2, например "US", "DE", "RU") и primary_language (ISO 639-1, например "en", "de", "ru") на основе ниши, названий досок и языка контента
- В reason объясни, почему выбрана эта страна/язык аудитории

ВАЖНО про заголовки и описания:
- generate_each_pin: true = AI генерирует УНИКАЛЬНЫЙ текст для КАЖДОГО пина
- generate_each_pin: false = ОДИН И ТОТ ЖЕ текст для всех пинов

Для КАЖДОЙ кампании укажи ВСЕ поля!

ФОРМАТ ОТВЕТА (строго JSON):
{
  "recommended_campaigns": [
    {
      "name": "Название кампании",
      "description": "Зачем эта кампания, какую цель решает",
      "provider": "seedream",
      "provider_reason": "Почему именно этот провайдер подходит",
      "provider_config": {"quality": "high", "aspect_ratio": "2:3", "version": "5"},
      "prompt_template": "Detailed English prompt for image generation: describe scene, subject, style, colors, lighting, composition. Be very specific. 2-4 sentences.",
      "prompt_rules": "professional studio lighting, no watermarks, no text overlays, high quality, 4k",
      "images_needed": false,
      "images_description": "",
      "title_config": {
        "generate_each_pin": true,
        "static_title": null,
        "title_style": "Короткий, SEO-оптимизированный, 5-10 слов, с ключевыми словами ниши",
        "title_examples": ["10 идей для...", "Как создать...", "Лучшие способы..."]
      },
      "description_config": {
        "generate_each_pin": true,
        "static_description": null,
        "description_style": "150-300 символов, с призывом к действию, эмодзи в начале",
        "description_examples": ["✨ Сохрани чтобы не потерять!", "📌 Подробнее в профиле"]
      },
      "pin_text_style": "SEO Pinterest копирайтинг: эмодзи в начале, ключевые слова, призыв сохранить",
      "board_recommendation": "Название доски куда постить",
      "schedule": {
        "daily_pins": 5,
        "primary_country": "US",
        "primary_language": "en",
        "reason": "Основная аудитория — англоязычные пользователи из США"
      },
      "require_approval": true,
      "approval_reason": "Рекомендую проверять качество первые 1-2 недели",
      "use_carousel": false,
      "carousel_reason": "Для данного типа контента лучше отдельные пины"
    }
  ],
  "general_tips": [
    "Совет по работе с платформой 1",
    "Совет 2"
  ],
  "summary": "Общий план действий на первый месяц в 2-3 предложения"
}

Отвечай ТОЛЬКО валидным JSON. Промпты для генерации на английском, остальное на русском.
Создай 2-3 разные кампании с разными провайдерами и целями.`,
		dateCtx,
		data.DetectedNiche,
		data.FollowerCount,
		data.BoardCount,
		data.PinCount,
		strings.Join(data.BoardNames, ", "),
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, "", fmt.Errorf("analyze onboarding campaign plan: %w", err)
	}

	var result model.CampaignPlanResult
	normalized, err := c.normalizeToJSONSchema(ctx, prompt, content, "onboarding_campaign_plan_result", schemaOnboardingCampaignPlanResult())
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
