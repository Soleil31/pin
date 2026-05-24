package gemini

import (
	"context"
	"fmt"
)

func (c *Client) normalizeToJSONSchema(ctx context.Context, prompt string, raw string, schemaName string, schema interface{}) (string, error) {
	messages := []Message{
		{
			Role: "developer",
			Content: "Ты — строгий JSON-валидатор и нормализатор.\n\n" +
				"Твоя задача: взять СЫРОЙ ответ модели (он может содержать текст, markdown и почти-json) и вернуть ТОЛЬКО валидный JSON, строго соответствующий указанной JSON Schema.\n\n" +
				"Жёсткие правила:\n" +
				"- Никакого текста до/после JSON\n" +
				"- Никаких ``` и markdown\n" +
				"- Никаких комментариев\n" +
				"- Если какого-то значения нет в сыром ответе — заполни безопасным значением по типу (\"\", 0, false, [], {})\n",
		},
		{
			Role:    "user",
			Content: fmt.Sprintf("Исходная задача:\n%s\n\nСырой ответ модели:\n%s\n\nВерни итог строго по схеме.", prompt, raw),
		},
	}

	return c.ChatWithMessages(ctx, messages, ChatOptions{
		UseGoogleSearch: false,
		ReasoningEffort: "low",
		IncludeThoughts: false,
		ResponseFormat: &ResponseFormat{
			Type: "json_schema",
			JSONSchema: JSONSchema{
				Name:   schemaName,
				Strict: true,
				Schema: schema,
			},
		},
	})
}
