package llm

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
)

// New returns a chat model that answers in JSON, for the agents that reply
// with structured output (planner, critic, analyse engine, judge).
func New(ctx context.Context, apiKey, baseURL, modelName string) (model.ToolCallingChatModel, error) {
	return newModel(ctx, apiKey, baseURL, modelName,
		&openai.ChatCompletionResponseFormat{Type: openai.ChatCompletionResponseFormatTypeJSONObject}, nil)
}

// NewPlanner is New with temperature 0 and a fixed seed, so the same goal gets
// the same plan as often as possible. The model must accept temperature 0
// (gpt-5.4 and gpt-4o-mini do; gpt-6.x does not).
func NewPlanner(ctx context.Context, apiKey, baseURL, modelName string) (model.ToolCallingChatModel, error) {
	// Sent as extra body fields: the client library refuses a temperature for
	// any "gpt-5*" model before sending, though gpt-5.4 accepts it.
	return newModel(ctx, apiKey, baseURL, modelName,
		&openai.ChatCompletionResponseFormat{Type: openai.ChatCompletionResponseFormatTypeJSONObject},
		map[string]any{"temperature": 0, "seed": 42})
}

// NewToolModel returns a chat model that answers in plain text, for agents that
// call tools. The model must support tool calling.
func NewToolModel(ctx context.Context, apiKey, baseURL, modelName string) (model.ToolCallingChatModel, error) {
	return newModel(ctx, apiKey, baseURL, modelName, nil, nil)
}

func newModel(ctx context.Context, apiKey, baseURL, modelName string, format *openai.ChatCompletionResponseFormat,
	extraFields map[string]any) (model.ToolCallingChatModel, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("llm: openai api key is not set (OPENAI_API_KEY)")
	}
	if modelName == "" {
		return nil, fmt.Errorf("llm: model name is not set")
	}
	// Temperature is left unset unless given: gpt-6.x only accepts its default.
	return openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:         apiKey,
		BaseURL:        baseURL,
		Model:          modelName,
		ResponseFormat: format,
		ExtraFields:    extraFields,
	})
}
