// Package engine holds the execution engines the supervisor hands tasks to.
// Each one stands in for a machine with its own capability profile.
package engine

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"

	"kestrel/internal/agent"
	"kestrel/internal/tools"
)

// Engine runs one task and returns its result.
type Engine func(ctx context.Context, task string) (string, error)

const researchPrompt = `You are a research engine, one step in a larger plan. Use
web_search to find the facts your task asks for, with focused queries. Searches
are limited and costly: plan them, use as few as you need, and never repeat a
query. If you are given feedback on a previous result, keep what was right and
search only for what the feedback says is missing or wrong.

Stay within your task:
- Report only the facts the task asks for, each with its source URL.
- Do not compare, rank, conclude or recommend unless the task itself asks you to;
  other steps of the plan do that.
- Do not research subjects the task does not name.
- Do not offer further help or ask questions: your answer goes to another step,
  not to a person.
- Do not invent facts the search results do not support.`

// Research is a ReAct agent that searches the web with tool calls, at most
// maxSearches times per task attempt.
func Research(ctx context.Context, m model.ToolCallingChatModel, search tool.BaseTool, maxSearches int) (Engine, error) {
	researcher, err := react.NewAgent(ctx, &react.AgentConfig{
		ToolCallingModel: m,
		ToolsConfig:      compose.ToolsNodeConfig{Tools: []tool.BaseTool{search}},
		MaxStep:          20, // each search round is 2 steps: model, then tool; the search budget stops it first
	})
	if err != nil {
		return nil, fmt.Errorf("research engine: %w", err)
	}
	return func(ctx context.Context, task string) (string, error) {
		reply, err := researcher.Generate(tools.WithSearchBudget(ctx, maxSearches), []*schema.Message{
			schema.SystemMessage(researchPrompt),
			schema.UserMessage(task),
		})
		if err != nil {
			return "", fmt.Errorf("research engine: %w", err)
		}
		return reply.Content, nil
	}, nil
}

const analysePrompt = `You are an analysis engine. Work only from the task and the
results you are given: compare, summarise, decide or write as the task asks.
Say so when the given results are not enough to support a conclusion.

Answer with JSON: {"result": "<your full answer>"}.`

// Analyse reasons over the results it is given. It has no tools.
func Analyse(m model.BaseChatModel) Engine {
	return func(ctx context.Context, task string) (string, error) {
		out, err := agent.Structured[struct {
			Result string `json:"result"`
		}](ctx, m, analysePrompt, task)
		if err != nil {
			return "", fmt.Errorf("analyse engine: %w", err)
		}
		return out.Result, nil
	}
}
