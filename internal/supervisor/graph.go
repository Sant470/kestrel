package supervisor

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/cloudwego/eino/compose"
)

// mermaidPrinter prints the compiled workflow as a Mermaid flowchart, like
// LangGraph's draw_mermaid. It maps each node id to its title for the labels.
type mermaidPrinter map[string]string

func (titles mermaidPrinter) OnFinish(_ context.Context, info *compose.GraphInfo) {
	// Mermaid ids cannot hold ":", so "task:a" becomes "a".
	name := func(key string) string {
		switch key {
		case compose.START:
			return "__start__"
		case compose.END:
			return "__end__"
		}
		return strings.TrimPrefix(key, "task:")
	}

	var nodes, edges []string
	for key := range info.Nodes {
		id := name(key)
		label := id
		if titles[id] != "" {
			label += ": " + titles[id]
		}
		label = strings.ReplaceAll(label, `"`, "#quot;")
		nodes = append(nodes, fmt.Sprintf("\t%s[\"%s\"]", id, label))
	}
	// Workflow dependencies show up as control edges, data edges or both.
	seen := map[string]bool{}
	for _, graphEdges := range []map[string][]string{info.Edges, info.DataEdges} {
		for from, tos := range graphEdges {
			for _, to := range tos {
				edge := fmt.Sprintf("\t%s --> %s", name(from), name(to))
				if !seen[edge] {
					seen[edge] = true
					edges = append(edges, edge)
				}
			}
		}
	}
	slices.Sort(nodes)
	slices.Sort(edges)

	// One log entry, so the web page gets the whole diagram in one event.
	log.Printf("workflow (Mermaid, paste into https://mermaid.live):\n```mermaid\nflowchart TD\n"+
		"\t__start__([start])\n\t__end__([end])\n%s\n%s\n```",
		strings.Join(nodes, "\n"), strings.Join(edges, "\n"))
}
