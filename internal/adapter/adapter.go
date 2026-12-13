// Package adapter defines the on-disk adapter format (one YAML per SaaS) and
// loads it. See docs/ADAPTER-FORMAT.md for the authoritative spec.
//
// Built with Go 1.22. The loader and Step decoding are exercised by the freee
// company_profile adapter via terraform import.
package adapter

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Adapter is one SaaS, stored as a directory under the user's adapters_dir:
//
//	<adapters_dir>/<key>/
//	  manifest.yaml            # adapter/base_url/version (this struct's yaml fields)
//	  resources/<type>.yaml    # one Resource per file; keyed by file name stem
//	  tests/                   # fixtures/golden for the maintainer skill
//
// Resources is populated from resources/*.yaml by the loader, not from YAML.
type Adapter struct {
	Key       string              `yaml:"adapter"`
	BaseURL   string              `yaml:"base_url"`
	Version   int                 `yaml:"version"`
	Resources map[string]Resource `yaml:"-"`
}

// Resource is one manageable type within a SaaS (e.g. "permission_role").
type Resource struct {
	Schema map[string]Attr `yaml:"schema"`
	ID     IDStrategy      `yaml:"id"`
	Read   []Step          `yaml:"read"`
	Create []Step          `yaml:"create"`
	Update []Step          `yaml:"update"`
	Delete DeleteOp        `yaml:"delete"`
	Import ImportOp        `yaml:"import"`
	List   []Step          `yaml:"list"`
}

// Attr is one Terraform-visible attribute.
type Attr struct {
	Type     string `yaml:"type"` // string|bool|number|list(string)|map(string)
	Required bool   `yaml:"required"`
	Optional bool   `yaml:"optional"`
	Computed bool   `yaml:"computed"`
}

// IDStrategy says how to recover a created resource's stable id.
type IDStrategy struct {
	From     string `yaml:"from"` // url|element|eval
	Pattern  string `yaml:"pattern"`
	Selector string `yaml:"selector"`
	Attr     string `yaml:"attr"`
	JS       string `yaml:"js"`
}

// DeleteOp wraps delete steps with an optional confirmation guard. An empty
// DeleteOp (no steps) means destroy only releases the resource from Terraform
// management (state drop) without changing the SaaS; non-empty steps are a
// genuinely destructive action and must set Guard == "confirm".
type DeleteOp struct {
	Guard string `yaml:"guard"` // "" | "confirm"
	Steps []Step `yaml:"steps"`
}

// ImportOp usually just reuses read (ref: read).
type ImportOp struct {
	Ref   string `yaml:"ref"`
	Steps []Step `yaml:"steps"`
}

// Step is a single-key YAML map whose key is the verb. yaml.Node is used so the
// verb and its heterogeneous args survive decoding; Decode() normalizes it.
type Step struct {
	Verb string
	// Args holds the decoded argument for simple verbs.
	Open   string
	Wait   WaitArgs
	Sel    SelArgs  // click/fill/type/select/check/uncheck/get/assert/screenshot
	Eval   EvalArgs // eval/get-via-eval
	Press  string
	Assert AssertArgs
	// Control forms.
	Foreach string // the list expression, e.g. "{{input.permissions}}"
	When    string // the condition expression
	Do      []Step // body of foreach/when
}

type WaitArgs struct {
	Selector  string `yaml:"selector"`
	TimeoutMS int    `yaml:"timeout_ms"`
	MS        int    `yaml:"-"` // set when `wait: "500"`
}

type SelArgs struct {
	Name      string `yaml:"name"` // get: output attribute name
	From      string `yaml:"from"` // get: value|text|attr:<name>
	Selector  string `yaml:"selector"`
	Text      string `yaml:"text"`  // fill/type
	Value     string `yaml:"value"` // select
	Path      string `yaml:"path"`  // screenshot
	TimeoutMS int    `yaml:"timeout_ms"`
}

type EvalArgs struct {
	Name string `yaml:"name"`
	JS   string `yaml:"js"`
}

type AssertArgs struct {
	Selector string `yaml:"selector"`
	JS       string `yaml:"js"`
}

// Load reads one SaaS adapter directory (manifest.yaml + resources/*.yaml).
func Load(saasDir string) (*Adapter, error) {
	b, err := os.ReadFile(filepath.Join(saasDir, "manifest.yaml"))
	if err != nil {
		return nil, err
	}
	var a Adapter
	if err := yaml.Unmarshal(b, &a); err != nil {
		return nil, fmt.Errorf("%s/manifest.yaml: %w", saasDir, err)
	}
	stem := filepath.Base(saasDir)
	if a.Key != "" && a.Key != stem {
		return nil, fmt.Errorf("%s: adapter key %q must equal directory name %q", saasDir, a.Key, stem)
	}
	if a.Key == "" {
		a.Key = stem
	}
	a.Resources = map[string]Resource{}
	resFiles, err := filepath.Glob(filepath.Join(saasDir, "resources", "*.yaml"))
	if err != nil {
		return nil, err
	}
	for _, rf := range resFiles {
		rb, err := os.ReadFile(rf)
		if err != nil {
			return nil, err
		}
		var r Resource
		if err := yaml.Unmarshal(rb, &r); err != nil {
			return nil, fmt.Errorf("%s: %w", rf, err)
		}
		name := filepath.Base(rf)
		name = name[:len(name)-len(filepath.Ext(name))]
		a.Resources[name] = r
	}
	return &a, nil
}

// LoadDir loads every SaaS subdirectory under root (skipping sdk/), keyed by
// adapter key.
func LoadDir(root string) (map[string]*Adapter, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	out := map[string]*Adapter{}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "sdk" {
			continue
		}
		a, err := Load(filepath.Join(root, e.Name()))
		if err != nil {
			return nil, err
		}
		out[a.Key] = a
	}
	return out, nil
}

// UnmarshalYAML decodes one step. A step is a mapping that is either a control
// form (`foreach`/`when` + `do`) or a single verb key whose value holds the
// args. See docs/ADAPTER-FORMAT.md "Steps" and "Control forms".
func (s *Step) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("step must be a mapping")
	}
	keys := map[string]*yaml.Node{}
	for i := 0; i+1 < len(value.Content); i += 2 {
		keys[value.Content[i].Value] = value.Content[i+1]
	}

	// Control forms carry `do` with `foreach` or `when`.
	if n, ok := keys["foreach"]; ok {
		s.Foreach = n.Value
		return decodeDo(keys, &s.Do)
	}
	if n, ok := keys["when"]; ok {
		s.When = n.Value
		return decodeDo(keys, &s.Do)
	}

	if len(keys) != 1 {
		names := make([]string, 0, len(keys))
		for k := range keys {
			names = append(names, k)
		}
		return fmt.Errorf("step must have exactly one verb, got %v", names)
	}
	for verb, n := range keys {
		s.Verb = verb
		switch verb {
		case "open":
			s.Open = n.Value
		case "press":
			s.Press = n.Value
		case "wait":
			if n.Kind == yaml.ScalarNode {
				ms, err := strconv.Atoi(n.Value)
				if err != nil {
					return fmt.Errorf("wait: %q is not milliseconds", n.Value)
				}
				s.Wait.MS = ms
			} else if err := n.Decode(&s.Wait); err != nil {
				return err
			}
		case "eval":
			return n.Decode(&s.Eval)
		case "assert":
			return n.Decode(&s.Assert)
		case "click", "fill", "type", "select", "check", "uncheck", "get", "screenshot":
			return n.Decode(&s.Sel)
		default:
			return fmt.Errorf("unknown step verb %q", verb)
		}
	}
	return nil
}

func decodeDo(keys map[string]*yaml.Node, do *[]Step) error {
	if n, ok := keys["do"]; ok {
		return n.Decode(do)
	}
	return nil
}
