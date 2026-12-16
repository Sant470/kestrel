package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// Structured asks the model and decodes its JSON answer into T.
func Structured[T any](ctx context.Context, m model.BaseChatModel, systemPrompt, input string) (T, error) {
	var out T
	reply, err := m.Generate(ctx, []*schema.Message{
		schema.SystemMessage(systemPrompt),
		schema.UserMessage(input),
	})
	if err != nil {
		return out, err
	}

	raw := reply.Content
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return out, fmt.Errorf("model returned no JSON: %.200q", raw)
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &out); err != nil {
		return out, fmt.Errorf("decode reply: %w", err)
	}
	return out, nil
}
