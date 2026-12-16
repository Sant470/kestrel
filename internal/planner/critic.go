package planner

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/model"

	"kestrel/internal/agent"
)

// Review is the critic's verdict on a DAG.
type Review struct {
	Approved bool   `json:"approved"`
	Feedback string `json:"feedback"`
}

const criticPrompt = `You review a DAG of subtasks planned for a goal. Check:

1. Coverage: together, do the nodes achieve the goal? Is any needed subtask missing?
2. Nodes: is each one concrete, with a single clear result? Flag nodes that are
   too broad, too vague, or redundant. A research node that covers several
   independent subjects is too broad: ask for one node per subject, so they run
   in parallel. A research node that also compares or recommends must leave that
   to an analyse node.
3. depends_on: is every listed dependency real (the node needs that result)? Is
   any dependency missing? Does any unnecessary dependency force independent work
   to run in sequence?
4. capability: does each node have the right one? "research" for nodes that need
   facts from the web, "analyse" for nodes that only reason over their
   dependencies' results.

Approve if the DAG is good enough to execute; do not nitpick wording.
Otherwise give specific, actionable feedback that refers to node ids.

Answer with JSON: {"approved", "feedback"}.`

// critique is the critic agent: it reviews a DAG against the goal.
func critique(ctx context.Context, m model.ToolCallingChatModel, goal string, dag DAG) (Review, error) {
	body, _ := json.MarshalIndent(dag, "", "  ")
	input := "Goal: " + goal + "\n\nDAG:\n" + string(body)
	review, err := agent.Structured[Review](ctx, m, criticPrompt, input)
	if err != nil {
		return Review{}, fmt.Errorf("critic: %w", err)
	}
	return review, nil
}
