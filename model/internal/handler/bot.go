// Package handler wires Telegram updates and HTTP callbacks into the service layer.
//
// Four commands cover the four theses of the diploma:
//
//   - /start    — user onboarding (upsert, welcome text)
//   - /connect  — Pinterest OAuth 2.0 (thesis 2.1.4)
//   - /analyze  — trigger the 7 parallel agents (thesis 2.1.2, 1.2.3 RAG)
//   - /publish  — run one autopost pass through all 5 duplicate-detection layers
//     (thesis 2.1.3)
package handler

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/sirupsen/logrus"

	"thesis/internal/service"
)

// Handler is a thin dispatcher over the Telegram bot.
type Handler struct {
	svc    service.Service
	logger *logrus.Logger
}

// New constructs a Handler.
func New(svc service.Service, logger *logrus.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

// Register attaches the four commands to the Telegram bot.
func (h *Handler) Register(tg *bot.Bot) {
	tg.RegisterHandler(bot.HandlerTypeMessageText, "/start", bot.MatchTypePrefix, h.onStart)
	tg.RegisterHandler(bot.HandlerTypeMessageText, "/connect", bot.MatchTypePrefix, h.onConnect)
	tg.RegisterHandler(bot.HandlerTypeMessageText, "/analyze", bot.MatchTypePrefix, h.onAnalyze)
	tg.RegisterHandler(bot.HandlerTypeMessageText, "/publish", bot.MatchTypePrefix, h.onPublish)
}

func (h *Handler) onStart(ctx context.Context, tg *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}
	userID := update.Message.From.ID

	if err := h.svc.UpsertUser(ctx, userID); err != nil {
		h.logger.WithError(err).Error("handler: upsert user")
	}

	text := strings.Join([]string{
		"Привет! Это slim-версия дипломного бота.",
		"",
		"Доступно:",
		"/connect — подключить Pinterest (OAuth 2.0)",
		"/analyze — запустить 7 параллельных AI-агентов",
		"/publish <board_id> <prompt> — опубликовать пин (через все 5 уровней детекции дубликатов)",
	}, "\n")

	_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   text,
	})
}

func (h *Handler) onConnect(ctx context.Context, tg *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}
	userID := update.Message.From.ID

	url, err := h.svc.BuildPinterestAuthURL(userID)
	if err != nil {
		_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "Ошибка: " + err.Error(),
		})
		return
	}

	_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   "Открой ссылку, авторизуй доступ — бот получит callback автоматически:\n" + url,
	})
}

func (h *Handler) onAnalyze(ctx context.Context, tg *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}
	userID := update.Message.From.ID
	chatID := update.Message.Chat.ID

	_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID, Text: "Запускаю 7 параллельных анализов... это занимает ~5–15 секунд.",
	})

	// accountID is not used in the slim mock of the agents; pass 0.
	result, err := h.svc.RunOnboardingAnalyses(ctx, userID, 0)
	if err != nil {
		_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID, Text: "Ошибка: " + err.Error(),
		})
		return
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Готово. %d/%d агентов завершились успешно.\n", result.CompletedCount, result.TotalCount)
	fmt.Fprintf(&sb, "Общее время (параллельно): %d мс.\n\n", result.DurationMs)
	fmt.Fprintln(&sb, "Время каждого агента (для сравнения с параллельным общим):")
	for name, o := range result.PerAgent {
		if o.Error != "" {
			fmt.Fprintf(&sb, "• %s — ошибка: %s\n", name, o.Error)
			continue
		}
		fmt.Fprintf(&sb, "• %s — %d мс\n", name, o.DurationMs)
	}

	_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID, Text: sb.String(),
	})
}

// onPublish expects the payload "/publish <board_id> <prompt>".
// Creates an ad-hoc campaign and immediately runs one autopost pass,
// which walks through all five duplicate-detection layers.
func (h *Handler) onPublish(ctx context.Context, tg *bot.Bot, update *models.Update) {
	if update.Message == nil {
		return
	}
	chatID := update.Message.Chat.ID

	parts := strings.SplitN(update.Message.Text, " ", 3)
	if len(parts) < 3 {
		_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Использование: /publish <board_id> <prompt>",
		})
		return
	}
	boardID := strings.TrimSpace(parts[1])
	prompt := strings.TrimSpace(parts[2])

	// The publish pipeline needs a campaign row to anchor the lease/claim work.
	// We create one on the fly so that the demo is self-contained.
	cid, err := h.svc.CreateCampaignForDemo(ctx, update.Message.From.ID, boardID, prompt)
	if err != nil {
		_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID, Text: "Ошибка создания кампании: " + err.Error(),
		})
		return
	}

	_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID, Text: "Кампания #" + strconv.FormatInt(cid, 10) + " — запускаю полный цикл...",
	})

	res, err := h.svc.RunAutopostOnce(ctx, cid)
	if err != nil {
		_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID, Text: "Ошибка: " + err.Error(),
		})
		return
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Кампания #%d, %d мс.\n", res.CampaignID, res.DurationMs)
	if res.DuplicateLayer != "" {
		fmt.Fprintf(&sb, "Сработал уровень детекции: %s.\nПубликации не было.", res.DuplicateLayer)
	} else {
		fmt.Fprintf(&sb, "Опубликовано. pin_id=%s\n%s", res.PinID, res.PinURL)
	}
	_, _ = tg.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: sb.String()})
}
