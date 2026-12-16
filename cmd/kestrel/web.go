package main

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

const maxGoalLength = 500

// serve runs the web page. Anyone with the URL can start runs on our API keys,
// so one goal runs at a time and at most maxRunsPerDay a day.
func serve(addr string, maxRunsPerDay int, solve func(context.Context, string) (string, error)) {
	var (
		running sync.Mutex // held for the whole run; also guards day and runs
		day     string
		runs    int
	)

	http.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})

	// /run streams one run to the page as server-sent events: "log" for each
	// log line, then "answer" or "fail", then "done".
	http.HandleFunc("GET /run", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		stream := &eventStream{w: w, flush: w.(http.Flusher).Flush}
		defer stream.send("done", "")

		goal := strings.TrimSpace(r.URL.Query().Get("goal"))
		switch {
		case goal == "":
			stream.send("fail", "Type a goal first.")
			return
		case len(goal) > maxGoalLength:
			stream.send("fail", fmt.Sprintf("Keep the goal under %d characters.", maxGoalLength))
			return
		}
		if !running.TryLock() {
			stream.send("fail", "Someone else's goal is running. Try again in a few minutes.")
			return
		}
		defer running.Unlock()
		if today := time.Now().UTC().Format(time.DateOnly); day != today {
			day, runs = today, 0
		}
		if runs >= maxRunsPerDay {
			stream.send("fail", fmt.Sprintf("Today's limit of %d runs is reached. Try again tomorrow (UTC).", maxRunsPerDay))
			return
		}
		runs++

		// Only one run at a time, so the process-wide log can go to its page.
		log.SetOutput(io.MultiWriter(os.Stderr, stream))
		defer log.SetOutput(os.Stderr)

		// Keep the connection alive through long silent steps.
		stop := make(chan struct{})
		defer close(stop)
		go func() {
			for t := time.NewTicker(15 * time.Second); ; {
				select {
				case <-t.C:
					stream.send("ping", "")
				case <-stop:
					t.Stop()
					return
				}
			}
		}()

		log.Printf("goal: %s", goal)
		// A closed page cancels r.Context(), which stops the run and its spending.
		answer, err := solve(r.Context(), goal)
		if err != nil {
			log.Printf("run failed: %v", err)
			stream.send("fail", "The run failed: "+err.Error())
			return
		}
		stream.send("answer", answer)
	})

	log.Printf("serving on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// eventStream writes server-sent events. Writes come from the log and from
// the keep-alive ticker, hence the lock.
type eventStream struct {
	mu    sync.Mutex
	w     io.Writer
	flush func()
}

func (s *eventStream) send(event, data string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	msg := "event: " + event + "\n"
	for _, line := range strings.Split(strings.TrimRight(data, "\n"), "\n") {
		msg += "data: " + line + "\n"
	}
	if _, err := io.WriteString(s.w, msg+"\n"); err != nil {
		return err
	}
	s.flush()
	return nil
}

// Write sends one log entry as a "log" event.
func (s *eventStream) Write(p []byte) (int, error) {
	if err := s.send("log", string(p)); err != nil {
		return 0, err
	}
	return len(p), nil
}
