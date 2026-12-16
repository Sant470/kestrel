package planner

import (
	"fmt"
	"slices"
	"strings"
)

// Node is one subtask. DependsOn lists the ids of the nodes whose results it
// needs, as in Argo Workflows (dependencies) or Docker Compose (depends_on).
// Capability says which kind of engine runs it: "research" or "analyse".
type Node struct {
	ID          string   `json:"id" yaml:"id"`
	Title       string   `json:"title" yaml:"title"`
	Description string   `json:"description" yaml:"description"`
	Capability  string   `json:"capability" yaml:"capability"`
	DependsOn   []string `json:"depends_on" yaml:"depends_on"`
}

// DAG is the plan for one goal.
type DAG struct {
	Goal  string `json:"-" yaml:"-"`
	Nodes []Node `json:"nodes" yaml:"nodes"`
}

// Validate checks ids, dependencies and that there is no cycle.
func (d DAG) Validate() error {
	if len(d.Nodes) == 0 {
		return fmt.Errorf("no nodes")
	}
	deps := map[string][]string{}
	for _, n := range d.Nodes {
		if n.ID == "" {
			return fmt.Errorf("node %q has no id", n.Title)
		}
		if _, dup := deps[n.ID]; dup {
			return fmt.Errorf("duplicate node id %q", n.ID)
		}
		if n.Capability != "research" && n.Capability != "analyse" {
			return fmt.Errorf("node %q has capability %q, want research or analyse", n.ID, n.Capability)
		}
		deps[n.ID] = n.DependsOn
	}
	for _, n := range d.Nodes {
		for _, dep := range n.DependsOn {
			if _, ok := deps[dep]; !ok {
				return fmt.Errorf("node %q depends on unknown node %q", n.ID, dep)
			}
		}
	}

	// Depth-first search along depends_on. Meeting a node that is still on
	// the current path means the path has looped back: a cycle.
	const (
		onPath = 1
		done   = 2
	)
	state := map[string]int{}
	var path []string
	var visit func(id string) error
	visit = func(id string) error {
		switch state[id] {
		case done:
			return nil
		case onPath:
			loop := path[slices.Index(path, id):]
			return fmt.Errorf("cycle, each node depends on the next: %s -> %s", strings.Join(loop, " -> "), id)
		}
		state[id] = onPath
		path = append(path, id)
		for _, dep := range deps[id] {
			if err := visit(dep); err != nil {
				return err
			}
		}
		path = path[:len(path)-1]
		state[id] = done
		return nil
	}
	for _, n := range d.Nodes {
		if err := visit(n.ID); err != nil {
			return err
		}
	}
	return nil
}
