// engine.go interprets an adapter's declarative steps against a browser.Client.
// It is the adapter runtime that the Terraform CRUD methods call.
//
// The read path (open/wait/get/eval/foreach/when + ResolveID) is exercised
// end-to-end via terraform import against live freee; write verbs
// (click/fill/select) are implemented but not yet run through an apply.
package adapter

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/nabinno/terraform-provider-browser/internal/browser"
)

// Engine runs one adapter's steps for one operation.
type Engine struct {
	Adapter        *Adapter
	Browser        *browser.Client
	ConfirmDestroy bool // mirrors TPB_CONFIRM_DESTROY; gates guarded deletes
}

// Scope is the per-resource evaluation context: session/profile live on the
// browser.Client; id/input are here.
type Scope struct {
	ID     string
	Input  map[string]any
	output map[string]any
}

func (sc *Scope) Output() map[string]any { return sc.output }

var tmpl = regexp.MustCompile(`\{\{\s*([^}]+?)\s*\}\}`)

func (e *Engine) expand(s string, sc *Scope, item any, index int) string {
	return tmpl.ReplaceAllStringFunc(s, func(m string) string {
		key := strings.TrimSpace(tmpl.FindStringSubmatch(m)[1])
		switch {
		case key == "base_url":
			return e.Adapter.BaseURL
		case key == "id":
			return sc.ID
		case key == "item":
			return fmt.Sprint(item)
		case key == "index":
			return fmt.Sprint(index)
		case strings.HasPrefix(key, "input."):
			// A missing input key must expand to "" (not fmt.Sprint(nil) ==
			// "<nil>"), so `when {{input.x}}` skips when x is unset.
			if v, ok := sc.Input[strings.TrimPrefix(key, "input.")]; ok {
				return fmt.Sprint(v)
			}
			return ""
		default:
			return "" // unknown key -> empty (bounded language)
		}
	})
}

// Run executes steps; get/eval results accumulate into sc.output.
func (e *Engine) Run(ctx context.Context, steps []Step, sc *Scope) error {
	if sc.output == nil {
		sc.output = map[string]any{}
	}
	return e.runSteps(ctx, steps, sc, nil, 0)
}

func (e *Engine) runSteps(ctx context.Context, steps []Step, sc *Scope, item any, index int) error {
	for _, st := range steps {
		if err := e.runStep(ctx, st, sc, item, index); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) runStep(ctx context.Context, st Step, sc *Scope, item any, idx int) error {
	b := e.Browser
	ex := func(s string) string { return e.expand(s, sc, item, idx) }

	switch st.Verb {
	case "open":
		return b.Open(ctx, ex(st.Open))
	case "wait":
		if st.Wait.Selector != "" {
			return b.WaitSelector(ctx, ex(st.Wait.Selector))
		}
		if st.Wait.MS > 0 {
			return b.WaitMs(ctx, st.Wait.MS)
		}
		return nil
	case "click":
		return b.Click(ctx, ex(st.Sel.Selector))
	case "fill":
		return b.Fill(ctx, ex(st.Sel.Selector), ex(st.Sel.Text))
	case "type":
		return b.Type(ctx, ex(st.Sel.Selector), ex(st.Sel.Text))
	case "select":
		return b.Select(ctx, ex(st.Sel.Selector), ex(st.Sel.Value))
	case "check":
		return b.Check(ctx, ex(st.Sel.Selector))
	case "uncheck":
		return b.Uncheck(ctx, ex(st.Sel.Selector))
	case "press":
		return b.Press(ctx, st.Press)
	case "screenshot":
		return b.Screenshot(ctx, ex(st.Sel.Path))
	case "get":
		return e.runGet(ctx, st, sc, ex)
	case "eval":
		v, err := b.Eval(ctx, ex(st.Eval.JS))
		if err != nil {
			return err
		}
		if st.Eval.Name != "" {
			sc.output[st.Eval.Name] = v
		}
		return nil
	case "assert":
		return e.runAssert(ctx, st, ex)
	case "", "control":
		return e.runControl(ctx, st, sc, item, idx)
	default:
		return fmt.Errorf("unknown step verb %q", st.Verb)
	}
}

func (e *Engine) runControl(ctx context.Context, st Step, sc *Scope, item any, idx int) error {
	switch {
	case st.Foreach != "":
		for i, it := range toList(sc.Input, strings.TrimPrefix(trimBraces(st.Foreach), "input.")) {
			if err := e.runSteps(ctx, st.Do, sc, it, i); err != nil {
				return err
			}
		}
		return nil
	case st.When != "":
		if truthy(e.expand(st.When, sc, item, idx)) {
			return e.runSteps(ctx, st.Do, sc, item, idx)
		}
		return nil
	default:
		return fmt.Errorf("control step without foreach/when")
	}
}

func (e *Engine) runGet(ctx context.Context, st Step, sc *Scope, ex func(string) string) error {
	what, attrName := "value", ""
	switch {
	case st.Sel.From == "text":
		what = "text"
	case strings.HasPrefix(st.Sel.From, "attr:"):
		what, attrName = "attr", strings.TrimPrefix(st.Sel.From, "attr:")
	}
	v, err := e.Browser.Get(ctx, what, attrName, ex(st.Sel.Selector))
	if err != nil {
		return err
	}
	if st.Sel.Name != "" {
		sc.output[st.Sel.Name] = strings.TrimSpace(v)
	}
	return nil
}

func (e *Engine) runAssert(ctx context.Context, st Step, ex func(string) string) error {
	if st.Assert.Selector != "" {
		ok, err := e.Browser.IsVisible(ctx, ex(st.Assert.Selector))
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("assert failed: %s not visible", st.Assert.Selector)
		}
		return nil
	}
	v, err := e.Browser.Eval(ctx, ex(st.Assert.JS))
	if err != nil {
		return err
	}
	if !truthy(fmt.Sprint(v)) {
		return fmt.Errorf("assert failed: %s is falsy", st.Assert.JS)
	}
	return nil
}

// ResolveID applies the adapter's id strategy after create.
func (e *Engine) ResolveID(ctx context.Context, r Resource, sc *Scope) (string, error) {
	switch r.ID.From {
	case "url":
		u, err := e.Browser.URL(ctx)
		if err != nil {
			return "", err
		}
		re, err := regexp.Compile(r.ID.Pattern)
		if err != nil {
			return "", err
		}
		m := re.FindStringSubmatch(u)
		if len(m) < 2 {
			return "", fmt.Errorf("id pattern %q did not match url %q", r.ID.Pattern, u)
		}
		return m[1], nil
	case "element":
		return e.Browser.Get(ctx, "attr", r.ID.Attr, r.ID.Selector)
	case "eval":
		v, err := e.Browser.Eval(ctx, r.ID.JS)
		return fmt.Sprint(v), err
	default:
		return "", fmt.Errorf("unknown id.from %q", r.ID.From)
	}
}

// --- bounded expression-language helpers ---

func trimBraces(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "{{")
	s = strings.TrimSuffix(s, "}}")
	return strings.TrimSpace(s)
}

func truthy(s string) bool { return s != "" && s != "false" && s != "0" && s != "[]" }

func toList(input map[string]any, key string) []any {
	switch v := input[key].(type) {
	case []any:
		return v
	case nil:
		return nil
	default:
		return []any{v}
	}
}
