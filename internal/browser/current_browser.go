// Package browser is the low-level transport: it drives the user's current
// Chrome through cb (agent-browser-current-browser) and exposes one typed
// method per browser verb. It holds no SaaS-specific knowledge — adapters do.
//
// Per the design (see docs/ADAPTER-FORMAT.md), cb needs no new subcommands for
// this: adapters call the existing
//
//	cb new --own-group "…" --profile <p>   (done once, session reused)
//	cb <session> open|click|fill|get|eval|…
//	cb <session> done
//
// Builds with Go 1.22; the read path is exercised end-to-end via terraform
// import against live freee (reference adapter in examples/adapters/freee).
package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Client is one pinned cb session. The provider creates it (cb new) and passes
// the name; a run reuses it across steps.
type Client struct {
	Script  string // path to agent-skills skills/agent-browser/agent-browser-current-browser/scripts/cb
	Session string // e.g. cb-1208074227-e31bb9
	Profile string // cb scope (informational; set at `cb new` time)
}

// run executes `node <cb> <session> <args...>` and returns stdout.
func (c Client) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "node", append([]string{c.Script, c.Session}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("cb %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (c Client) Open(ctx context.Context, url string) error {
	_, err := c.run(ctx, "open", url)
	return err
}
func (c Client) Click(ctx context.Context, sel string) error {
	_, e := c.run(ctx, "click", sel)
	return e
}
func (c Client) Fill(ctx context.Context, sel, v string) error {
	_, e := c.run(ctx, "fill", sel, v)
	return e
}
func (c Client) Type(ctx context.Context, sel, v string) error {
	_, e := c.run(ctx, "type", sel, v)
	return e
}
func (c Client) Select(ctx context.Context, sel, v string) error {
	_, e := c.run(ctx, "select", sel, v)
	return e
}
func (c Client) Check(ctx context.Context, sel string) error {
	_, e := c.run(ctx, "check", sel)
	return e
}
func (c Client) Uncheck(ctx context.Context, sel string) error {
	_, e := c.run(ctx, "uncheck", sel)
	return e
}
func (c Client) Press(ctx context.Context, key string) error {
	_, e := c.run(ctx, "press", key)
	return e
}
func (c Client) Screenshot(ctx context.Context, path string) error {
	_, e := c.run(ctx, "screenshot", path)
	return e
}

func (c Client) WaitSelector(ctx context.Context, sel string) error {
	_, e := c.run(ctx, "wait", sel)
	return e
}
func (c Client) WaitMs(ctx context.Context, ms int) error {
	_, e := c.run(ctx, "wait", strconv.Itoa(ms))
	return e
}

// Get reads one value. what is "value" | "text" | "attr"; attrName only for "attr".
func (c Client) Get(ctx context.Context, what, attrName, sel string) (string, error) {
	args := []string{"get", what}
	if what == "attr" {
		args = append(args, attrName)
	}
	return c.run(ctx, append(args, sel)...)
}

func (c Client) URL(ctx context.Context) (string, error) { return c.run(ctx, "get", "url") }

func (c Client) IsVisible(ctx context.Context, sel string) (bool, error) {
	out, err := c.run(ctx, "is", "visible", sel)
	return strings.Contains(out, "true"), err
}

// Eval runs JS and returns its decoded JSON value.
func (c Client) Eval(ctx context.Context, js string) (any, error) {
	out, err := c.run(ctx, "eval", js, "--json")
	if err != nil {
		return nil, err
	}
	var env struct {
		Data struct {
			Result any `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		return strings.TrimSpace(out), nil
	}
	return env.Data.Result, nil
}
