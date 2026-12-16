// Package planner turns a goal into a DAG of subtasks using reflection:
// the planner drafts, the critic reviews, the planner revises.
package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/cloudwego/eino/components/model"

	"kestrel/internal/agent"
)

// Result is the final DAG and how the loop ended.
type Result struct {
	DAG      DAG
	Approved bool
	Rounds   int
	Feedback string
}

// Plan runs planner -> critic rounds until the critic approves
// or maxIterations is reached.
func Plan(ctx context.Context, m model.ToolCallingChatModel, goal string, maxIterations int) (Result, error) {
	var (
		dag      *DAG
		valid    *DAG
		feedback string
	)
	for round := 1; round <= maxIterations; round++ {
		log.Printf("round %d: planner drafting the plan", round)
		next, err := draft(ctx, m, goal, dag, feedback)
		if err != nil {
			return Result{}, err
		}
		dag = &next

		// A broken DAG goes straight back to the planner, skipping the critic.
		if err := dag.Validate(); err != nil {
			feedback = "The DAG is invalid: " + err.Error() + ". Fix it."
			log.Printf("round %d: invalid DAG: %v", round, err)
			continue
		}
		valid = dag

		log.Printf("round %d: critic reviewing the plan", round)
		review, err := critique(ctx, m, goal, *dag)
		if err != nil {
			return Result{}, err
		}
		if review.Approved {
			log.Printf("round %d: critic approved the DAG", round)
			return Result{DAG: *dag, Approved: true, Rounds: round, Feedback: review.Feedback}, nil
		}
		feedback = review.Feedback
		log.Printf("round %d: critic asked for changes: %s", round, feedback)
	}

	if valid == nil {
		return Result{}, fmt.Errorf("planner: no valid DAG after %d rounds: %s", maxIterations, feedback)
	}
	return Result{DAG: *valid, Approved: false, Rounds: maxIterations, Feedback: feedback}, nil
}

const plannerPrompt = `You are a planner. Turn the user's goal into a DAG of subtasks.

- Nodes: each is one concrete, self-contained subtask with a clear result.
- Split research: give each independent subject or question its own research node,
  so they run in parallel. Never research several subjects in one node, e.g.
  "research frameworks A, B and C" is three nodes, one per framework.
- If the subjects are not known until they are found (e.g. "the three most popular
  X"), add a research node that only identifies them, then one research node per
  subject that depends on it ("research the 1st X found by identify-x", ...).
- Research nodes only gather facts. Comparing, judging, recommending and writing
  belong in analyse nodes that depend on them.
- depends_on: list in B's depends_on the id of A only if B needs A's result.
  Subtasks that do not need each other do not depend on each other, so they can
  run in parallel. A node that needs nothing has an empty depends_on.
- No cycles. Every id in depends_on must be another node of the DAG.
- capability: "research" if the subtask needs facts from the web; "analyse" if it
  only reasons over the results of the nodes it depends on (compare, summarise,
  decide, write).
- The nodes that no other node depends on together achieve the goal.
- Beyond that split, do not add nodes the goal does not need.

If you are given a previous DAG and feedback, return the full revised DAG,
addressing every point of the feedback.

Answer with JSON: {"nodes": [{"id", "title", "description", "capability", "depends_on": [ids]}]}.`

// draft is the planner agent: a first DAG, or a revision using the feedback.
func draft(ctx context.Context, m model.ToolCallingChatModel, goal string, previous *DAG, feedback string) (DAG, error) {
	input := "Goal: " + goal
	if previous != nil {
		prev, _ := json.MarshalIndent(previous, "", "  ")
		input += "\n\nPREVIOUS DAG:\n" + string(prev) + "\n\nFEEDBACK TO ADDRESS:\n" + feedback
	}
	dag, err := agent.Structured[DAG](ctx, m, plannerPrompt, input)
	if err != nil {
		return DAG{}, fmt.Errorf("planner: %w", err)
	}
	dag.Goal = goal
	return dag, nil
}
