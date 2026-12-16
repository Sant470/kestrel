package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"

	"kestrel/config"
	"kestrel/internal/engine"
	"kestrel/internal/llm"
	"kestrel/internal/planner"
	"kestrel/internal/supervisor"
	"kestrel/internal/tools"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal(`usage: kestrel "<goal>"  or  kestrel serve`)
	}

	appConfig := config.GetAppConfig("config.yaml", "./")
	ctx := context.Background()
	openai := appConfig.OPENAI

	chatModel, err := llm.New(ctx, openai.APIKey, openai.BaseURL, openai.Model)
	if err != nil {
		log.Fatalf("chat model: %v", err)
	}
	plannerModel, err := llm.NewPlanner(ctx, openai.APIKey, openai.BaseURL, openai.PlannerModel)
	if err != nil {
		log.Fatalf("planner model: %v", err)
	}
	workerModel, err := llm.NewToolModel(ctx, openai.APIKey, openai.BaseURL, openai.WorkerModel)
	if err != nil {
		log.Fatalf("worker model: %v", err)
	}
	search, err := tools.NewTavily(appConfig.TAVILY.APIKey)
	if err != nil {
		log.Fatalf("search tool: %v", err)
	}
	research, err := engine.Research(ctx, workerModel, search, appConfig.MaxSearches)
	if err != nil {
		log.Fatalf("engine: %v", err)
	}
	// One engine per capability; each stands in for a machine with that profile.
	engines := map[string]engine.Engine{
		"research": research,
		"analyse":  engine.Analyse(chatModel),
	}

	// solve plans the goal, then executes the plan and returns the final answer.
	solve := func(ctx context.Context, goal string) (string, error) {
		result, err := planner.Plan(ctx, plannerModel, goal, appConfig.MaxIterations)
		if err != nil {
			return "", fmt.Errorf("plan: %w", err)
		}
		dag := result.DAG

		status := "approved by the critic"
		if !result.Approved {
			status = "NOT approved (max_iterations reached)"
		}
		log.Printf("plan %s after %d round(s)", status, result.Rounds)
		fmt.Printf("\nGoal: %s\n\n", dag.Goal)
		enc := yaml.NewEncoder(os.Stdout)
		enc.SetIndent(2)
		if err := enc.Encode(dag); err != nil {
			return "", fmt.Errorf("print DAG: %w", err)
		}
		if !result.Approved {
			log.Printf("critic's last feedback: %s", result.Feedback)
		}

		log.Printf("executing the plan")
		answer, err := supervisor.Run(ctx, dag, engines, chatModel, appConfig.MaxAttempts)
		if err != nil {
			return "", fmt.Errorf("execute: %w", err)
		}
		return answer, nil
	}

	if len(os.Args) == 2 && os.Args[1] == "serve" {
		serve(":"+appConfig.Port, appConfig.MaxRunsPerDay, solve)
		return
	}

	answer, err := solve(ctx, strings.Join(os.Args[1:], " "))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("\n== Answer\n%s\n", answer)
}
