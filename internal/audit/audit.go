// Package audit emits one structured record per browser operation: always to
// Terraform's logs (tflog), and additionally as one JSON line to a file when a
// path is configured (provider audit_log / TPB_AUDIT_LOG). A record answers
// who / when / which setting / how + outcome, for a durable change trail.
//
// Note: records include the declared input values (what was set), same
// sensitivity as Terraform state — choose the audit_log path and retention
// accordingly.
package audit

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// Record is one operation's audit line.
type Record struct {
	Time    string            `json:"time"`
	Op      string            `json:"op"`
	Adapter string            `json:"adapter"`
	Type    string            `json:"type"`
	ID      string            `json:"id,omitempty"`
	Actor   string            `json:"actor"`
	Session string            `json:"session,omitempty"`
	Input   map[string]string `json:"input,omitempty"`
	Outcome string            `json:"outcome"` // "ok" | "error"
	Error   string            `json:"error,omitempty"`
	DurMS   int64             `json:"ms"`
}

// Entry is an in-flight operation; Finish completes and emits it.
type Entry struct {
	rec   Record
	path  string
	start time.Time
}

// Start stamps the actor and captures the operation's inputs. path is the
// optional JSONL destination ("" = tflog only).
func Start(op, adapter, typ, id, session, path string, input map[string]string) *Entry {
	return &Entry{
		rec: Record{
			Op: op, Adapter: adapter, Type: typ, ID: id,
			Actor: Actor(), Session: session, Input: input,
		},
		path:  path,
		start: time.Now(),
	}
}

// Finish records the outcome and writes the record to tflog and, if configured,
// the JSONL file. id may have been resolved during the operation, so pass the
// final value.
func (e *Entry) Finish(ctx context.Context, id string, opErr error) {
	if id != "" {
		e.rec.ID = id
	}
	e.rec.Time = e.start.UTC().Format(time.RFC3339)
	e.rec.DurMS = time.Since(e.start).Milliseconds()
	if opErr != nil {
		e.rec.Outcome = "error"
		e.rec.Error = opErr.Error()
	} else {
		e.rec.Outcome = "ok"
	}

	fields := map[string]any{
		"op": e.rec.Op, "adapter": e.rec.Adapter, "type": e.rec.Type,
		"id": e.rec.ID, "actor": e.rec.Actor, "session": e.rec.Session,
		"outcome": e.rec.Outcome, "ms": e.rec.DurMS,
	}
	if e.rec.Error != "" {
		fields["error"] = e.rec.Error
	}
	tflog.Info(ctx, "browser_resource operation", fields)

	if e.path == "" {
		return
	}
	b, err := json.Marshal(e.rec)
	if err != nil {
		tflog.Warn(ctx, "audit: marshal failed", map[string]any{"error": err.Error()})
		return
	}
	if err := appendLine(e.path, b); err != nil {
		tflog.Warn(ctx, "audit: write failed", map[string]any{"path": e.path, "error": err.Error()})
	}
}

// appendLine appends one line. O_APPEND makes each small write atomic on a
// local filesystem, so serialization across goroutines/processes is not needed.
func appendLine(path string, line []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// Actor is TPB_ACTOR if set (so CI can inject the real principal), else a
// best-effort user@host.
func Actor() string {
	if a := os.Getenv("TPB_ACTOR"); a != "" {
		return a
	}
	u := os.Getenv("USER")
	if u == "" {
		u = "unknown"
	}
	h, err := os.Hostname()
	if err != nil || h == "" {
		h = "unknown"
	}
	return u + "@" + h
}
