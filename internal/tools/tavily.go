// Package tools holds the tools agents can call.
package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync/atomic"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
)

type searchInput struct {
	Query string `json:"query" jsonschema_description:"what to search the web for"`
}

type searchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Content string `json:"content"`
}

type budgetKey struct{}

// WithSearchBudget allows at most n web searches under ctx. Each search costs
// Tavily credits.
func WithSearchBudget(ctx context.Context, n int) context.Context {
	left := &atomic.Int32{}
	left.Store(int32(n))
	return context.WithValue(ctx, budgetKey{}, left)
}

// NewTavily returns a web search tool backed by the Tavily search API.
func NewTavily(apiKey string) (tool.InvokableTool, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("tools: tavily api key is not set (TAVILY_API_KEY)")
	}
	return utils.InferTool("web_search", "Search the web. Returns the top results with title, url and content.",
		func(ctx context.Context, in searchInput) ([]searchResult, error) {
			// Out of budget: no search, tell the model to answer instead.
			if left, ok := ctx.Value(budgetKey{}).(*atomic.Int32); ok && left.Add(-1) < 0 {
				return []searchResult{{Title: "Search limit reached",
					Content: "No searches left for this task. Answer now with the results you already have."}}, nil
			}
			log.Printf("web_search: %q", in.Query)
			return tavilySearch(ctx, apiKey, in.Query)
		})
}

func tavilySearch(ctx context.Context, apiKey, query string) ([]searchResult, error) {
	body, _ := json.Marshal(map[string]any{"query": query, "max_results": 5})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tavily: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tavily: %s", resp.Status)
	}
	var out struct {
		Results []searchResult `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("tavily: decode reply: %w", err)
	}
	return out.Results, nil
}
