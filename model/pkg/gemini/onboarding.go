package gemini

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// PinterestAccountData holds Pinterest account information for analysis.
type PinterestAccountData struct {
	Username       string
	AccountType    string
	BoardCount     int
	PinCount       int
	FollowerCount  int
	BoardNames     []string
	SamplePinNames []string
}

// OnboardingAnalysis contains the AI analysis result.
type OnboardingAnalysis struct {
	RawContent    string
	DetectedNiche string
}

// AnalyzePinterestAccount analyzes a Pinterest account and returns personalized recommendations.
func (c *Client) AnalyzePinterestAccount(ctx context.Context, data PinterestAccountData) (*OnboardingAnalysis, error) {
	year := time.Now().Year()

	prompt := fmt.Sprintf(`Ты — эксперт по Pinterest маркетингу. Используй Google Search для актуальных данных.

ДАННЫЕ АККАУНТА PINTEREST:
- Юзернейм: @%s
- Тип аккаунта: %s
- Количество досок: %d
- Количество пинов: %d
- Подписчики: %d
- Названия досок: %s
- Примеры названий пинов: %s

ЗАДАЧА:
1. Определи нишу/тематику этого аккаунта на основе досок и пинов
2. Используй Google Search чтобы найти АКТУАЛЬНЫЕ тренды Pinterest %d в этой нише
3. Дай персонализированные рекомендации:
   - Какой контент сейчас вирусится в этой нише
   - Ключевые слова для SEO
   - Лучшее время постинга
   - Идеи для новых пинов

ФОРМАТ ОТВЕТА:
- Используй Markdown-разметку: *жирный*, _курсив_
- Заголовки делай жирными: *ЗАГОЛОВОК*
- Списки делай с эмодзи (🔥, 🎯, 📊, 💡, ⏰, 🔑), НЕ используй символы * или • в начале строки для списков
- Между секциями добавляй пустую строку
- Максимум 3000 символов

Ответ на русском, кратко и по делу.`,
		data.Username,
		data.AccountType,
		data.BoardCount,
		data.PinCount,
		data.FollowerCount,
		strings.Join(data.BoardNames, ", "),
		strings.Join(data.SamplePinNames, ", "),
		year,
	)

	content, err := c.Chat(ctx, prompt, DefaultChatOptions())
	if err != nil {
		return nil, fmt.Errorf("analyze pinterest account: %w", err)
	}

	return &OnboardingAnalysis{
		RawContent: content,
	}, nil
}
