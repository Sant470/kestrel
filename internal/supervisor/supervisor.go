// Package supervisor executes a planned DAG. It hands each task to the engine
// for the task's capability, has a judge check the result, and asks the engine
// to rework it when the judge is not satisfied.
package supervisor

import (
	"context"
	"fmt"
	"log"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/compose"

	"kestrel/internal/agent"
	"kestrel/internal/engine"
	"kestrel/internal/planner"
)

// Verdict is the judge's view of one task result.
type Verdict struct {
	Accepted bool   `json:"accepted"`
	Feedback string `json:"feedback"`
}

// Run executes the DAG as an Eino workflow and returns a short final answer to
// the goal. A node starts once every node it depends on has finished, so
// independent nodes run in parallel. Each node receives the results of its
// dependencies, and a last "answer" node condenses all of them.
func Run(ctx context.Context, dag planner.DAG, engines map[string]engine.Engine, judge model.BaseChatModel, maxAttempts int) (string, error) {
	titles := map[string]string{}
	for _, n := range dag.Nodes {
		if engines[n.Capability] == nil {
			return "", fmt.Errorf("supervisor: no engine for capability %q (node %s)", n.Capability, n.ID)
		}
		titles[n.ID] = n.Title
	}

	// Workflow nodes get a "task:" prefix so a node id can never clash with
	// Eino's reserved "start" and "end", or with "answer".
	wf := compose.NewWorkflow[string, string]()
	answer := wf.AddLambdaNode("answer", compose.InvokableLambda(
		func(ctx context.Context, results map[string]any) (string, error) {
			return finalAnswer(ctx, dag, results, judge)
		}))
	for _, n := range dag.Nodes {
		task := wf.AddLambdaNode("task:"+n.ID, compose.InvokableLambda(
			func(ctx context.Context, deps map[string]any) (string, error) {
				return runTask(ctx, dag.Goal, n, deps, titles, engines[n.Capability], judge, maxAttempts)
			}))
		if len(n.DependsOn) == 0 {
			task.AddDependency(compose.START)
		}
		for _, dep := range n.DependsOn {
			task.AddInput("task:"+dep, compose.ToField(dep))
		}
		answer.AddInput("task:"+n.ID, compose.ToField(n.ID))
	}
	wf.End().AddInput("answer")

	run, err := wf.Compile(ctx, compose.WithGraphCompileCallbacks(mermaidPrinter(titles)))
	if err != nil {
		return "", fmt.Errorf("supervisor: build workflow: %w", err)
	}
	out, err := run.Invoke(ctx, dag.Goal)
	if err != nil {
		return "", fmt.Errorf("supervisor: %w", err)
	}
	return out, nil
}

const answerPrompt = `You write the final answer to a goal from the results of the
tasks that worked on it. Be concise and precise:
- Open with the direct answer in one or two sentences.
- Then at most 5 short bullets with the key facts, figures or reasons behind it.
- Use only what the task results support; say plainly if something is uncertain.
- End with a "Sources:" line listing at most 3 of the most relevant URLs.
- No preamble, no repetition, no offers of further help. Stay under 200 words.

Answer with JSON: {"answer": "<the answer, as Markdown>"}.`

// finalAnswer condenses all task results into one short answer to the goal.
func finalAnswer(ctx context.Context, dag planner.DAG, results map[string]any, m model.BaseChatModel) (string, error) {
	input := "Goal: " + dag.Goal
	for _, n := range dag.Nodes {
		input += fmt.Sprintf("\n\nResult of %s (%s):\n%s", n.ID, n.Title, results[n.ID])
	}
	log.Printf("writing the final answer")
	out, err := agent.Structured[struct {
		Answer string `json:"answer"`
	}](ctx, m, answerPrompt, input)
	if err != nil {
		return "", fmt.Errorf("final answer: %w", err)
	}
	return out.Answer, nil
}

const judgePrompt = `You check the result of one task from a larger plan. Accept it if
it does what the task asks, is specific, and is supported by its sources or inputs.
Reject it if it goes beyond the task: covering subjects the task does not name,
or comparing, concluding or recommending when the task only asks for facts. Other
tasks of the plan do that work. Do not nitpick style. Otherwise give specific,
actionable feedback on what is missing, wrong or out of scope.

Answer with JSON: {"accepted", "feedback"}.`

// runTask gives one task to its engine and has the judge check the result,
// retrying with the judge's feedback until it is accepted or out of attempts.
func runTask(ctx context.Context, goal string, n planner.Node, deps map[string]any, titles map[string]string,
	run engine.Engine, judge model.BaseChatModel, maxAttempts int) (string, error) {
	task := "Overall goal: " + goal + "\n\nYour task: " + n.Title + "\n" + n.Description
	for _, dep := range n.DependsOn {
		task += fmt.Sprintf("\n\nResult of %s (%s):\n%s", dep, titles[dep], deps[dep])
	}

	var result, feedback string
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		input := task
		if feedback != "" {
			input += "\n\nYOUR PREVIOUS RESULT:\n" + result + "\n\nFEEDBACK TO ADDRESS:\n" + feedback
		}
		log.Printf("task %s: %s engine, attempt %d", n.ID, n.Capability, attempt)
		var err error
		if result, err = run(ctx, input); err != nil {
			return "", fmt.Errorf("task %s: %w", n.ID, err)
		}

		log.Printf("task %s: judge checking attempt %d", n.ID, attempt)
		verdict, err := agent.Structured[Verdict](ctx, judge, judgePrompt, task+"\n\nRESULT:\n"+result)
		if err != nil {
			return "", fmt.Errorf("task %s: judge: %w", n.ID, err)
		}
		if verdict.Accepted {
			log.Printf("task %s: accepted", n.ID)
			return result, nil
		}
		feedback = verdict.Feedback
		log.Printf("task %s: judge asked for rework: %s", n.ID, feedback)
	}
	log.Printf("task %s: not accepted after %d attempts, passing on the last result", n.ID, maxAttempts)
	return result, nil
}
