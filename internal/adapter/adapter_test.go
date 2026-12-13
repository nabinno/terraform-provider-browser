package adapter

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestStepUnmarshal(t *testing.T) {
	const doc = `
- open: "http://x"
- wait: { selector: "#a", timeout_ms: 500 }
- wait: "300"
- fill: { selector: "#b", text: "t" }
- get: { name: "n", from: "value", selector: "#c" }
- eval: { name: "e", js: "1+1" }
- foreach: "{{input.xs}}"
  do:
    - check: { selector: ".x[value='{{item}}']" }
- when: "{{input.flag}}"
  do:
    - click: { selector: "#go" }
`
	var steps []Step
	if err := yaml.Unmarshal([]byte(doc), &steps); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(steps) != 8 {
		t.Fatalf("got %d steps, want 8", len(steps))
	}
	if steps[0].Verb != "open" || steps[0].Open != "http://x" {
		t.Errorf("open step = %+v", steps[0])
	}
	if steps[1].Verb != "wait" || steps[1].Wait.Selector != "#a" || steps[1].Wait.TimeoutMS != 500 {
		t.Errorf("wait(selector) step = %+v", steps[1])
	}
	if steps[2].Wait.MS != 300 {
		t.Errorf("wait(ms) = %d, want 300", steps[2].Wait.MS)
	}
	if steps[4].Verb != "get" || steps[4].Sel.Name != "n" || steps[4].Sel.From != "value" {
		t.Errorf("get step = %+v", steps[4])
	}
	if steps[5].Verb != "eval" || steps[5].Eval.Name != "e" {
		t.Errorf("eval step = %+v", steps[5])
	}
	if steps[6].Foreach != "{{input.xs}}" || len(steps[6].Do) != 1 || steps[6].Do[0].Verb != "check" {
		t.Errorf("foreach step = %+v", steps[6])
	}
	if steps[7].When != "{{input.flag}}" || len(steps[7].Do) != 1 || steps[7].Do[0].Verb != "click" {
		t.Errorf("when step = %+v", steps[7])
	}
}

func TestStepUnmarshalRejectsMultiVerb(t *testing.T) {
	var steps []Step
	err := yaml.Unmarshal([]byte("- {open: a, click: b}\n"), &steps)
	if err == nil {
		t.Fatal("want error for a step with two verbs, got nil")
	}
}

func TestLoad(t *testing.T) {
	saas := filepath.Join(t.TempDir(), "demo")
	mustWrite(t, filepath.Join(saas, "manifest.yaml"),
		"adapter: demo\nbase_url: https://demo\nversion: 1\n")
	mustWrite(t, filepath.Join(saas, "resources", "thing.yaml"), `schema:
  name: { type: string, required: true }
id: { from: url, pattern: "/x/(\\d+)" }
read:
  - open: "{{base_url}}/x/{{id}}"
  - get: { name: "name", from: "value", selector: "#n" }
`)

	a, err := Load(saas)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if a.Key != "demo" || a.BaseURL != "https://demo" || a.Version != 1 {
		t.Errorf("manifest = %+v", a)
	}
	r, ok := a.Resources["thing"]
	if !ok {
		t.Fatalf("resource %q not loaded; have %v", "thing", a.Resources)
	}
	if len(r.Read) != 2 || !r.Schema["name"].Required || r.ID.From != "url" {
		t.Errorf("resource = %+v", r)
	}
}

func TestLoadRejectsKeyDirMismatch(t *testing.T) {
	saas := filepath.Join(t.TempDir(), "demo")
	mustWrite(t, filepath.Join(saas, "manifest.yaml"), "adapter: other\n")
	if _, err := Load(saas); err == nil {
		t.Fatal("want error when adapter key != directory name, got nil")
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
