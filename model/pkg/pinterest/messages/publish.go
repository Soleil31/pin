package messages

import "thesis/pkg/pinterest/apierror"

const (
	CodeUnableToReachURL = 2786
)

func PublishFailedText(apiErr *apierror.APIError) string {
	text := "⚠️ Не удалось опубликовать пин в Pinterest."
	if apiErr != nil && apiErr.Code == CodeUnableToReachURL {
		text += "\n\nPinterest не удалось скачать файл. Обычно это происходит, если файл слишком большой."
	}
	text += "\n\nПопробуй ещё раз или сгенерируй контент меньшего размера.\n\nВернуться в начало: /start"
	return text
}
