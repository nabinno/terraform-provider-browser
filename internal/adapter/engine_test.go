package adapter

import "testing"

func TestExpand(t *testing.T) {
	e := &Engine{Adapter: &Adapter{BaseURL: "https://x"}}
	sc := &Scope{ID: "42", Input: map[string]any{"name": "foo"}}

	got := e.expand("{{base_url}}/r/{{id}}/{{input.name}}/{{input.missing}}/{{index}}/{{item}}", sc, "IT", 3)
	want := "https://x/r/42/foo//3/IT"
	if got != want {
		t.Fatalf("expand = %q, want %q", got, want)
	}

	// An unknown key and a missing input both expand to "" (bounded language),
	// so `when {{input.missing}}` is falsy rather than the literal "<nil>".
	if got := e.expand("{{bogus}}", sc, nil, 0); got != "" {
		t.Errorf("unknown key = %q, want empty", got)
	}
}

func TestTruthy(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"x", true}, {"true", true}, {"1", true},
		{"", false}, {"false", false}, {"0", false}, {"[]", false},
	} {
		if got := truthy(tc.in); got != tc.want {
			t.Errorf("truthy(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestToList(t *testing.T) {
	in := map[string]any{"xs": []any{"a", "b"}, "one": "x"}
	if got := toList(in, "xs"); len(got) != 2 {
		t.Errorf("list value: len = %d, want 2", len(got))
	}
	if got := toList(in, "one"); len(got) != 1 || got[0] != "x" {
		t.Errorf("scalar value: got %v, want [x]", got)
	}
	if got := toList(in, "absent"); got != nil {
		t.Errorf("absent key: got %v, want nil", got)
	}
}

func TestTrimBraces(t *testing.T) {
	if got := trimBraces("  {{ input.xs }} "); got != "input.xs" {
		t.Errorf("trimBraces = %q, want %q", got, "input.xs")
	}
}
