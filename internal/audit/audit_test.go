package audit

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFinishWritesJSONL(t *testing.T) {
	t.Setenv("TPB_ACTOR", "ci@runner")
	path := filepath.Join(t.TempDir(), "audit.jsonl")

	Start("update", "freee", "company_profile", "", "cb-tf-freee", path,
		map[string]string{"display_name": "Example Co."}).
		Finish(context.Background(), "42", nil)
	Start("delete", "freee", "permission_role", "7", "cb-tf-freee", path, nil).
		Finish(context.Background(), "7", errors.New("boom"))

	recs := readRecords(t, path)
	if len(recs) != 2 {
		t.Fatalf("got %d records, want 2", len(recs))
	}

	if recs[0].Op != "update" || recs[0].Outcome != "ok" || recs[0].ID != "42" {
		t.Errorf("record 0 = %+v", recs[0])
	}
	if recs[0].Actor != "ci@runner" || recs[0].Input["display_name"] != "Example Co." {
		t.Errorf("record 0 actor/input = %+v", recs[0])
	}
	if recs[0].Time == "" || recs[0].DurMS < 0 {
		t.Errorf("record 0 time/ms = %+v", recs[0])
	}
	if recs[1].Outcome != "error" || recs[1].Error != "boom" {
		t.Errorf("record 1 = %+v", recs[1])
	}
}

func TestFinishNoPathNoFile(t *testing.T) {
	// path "" must not panic and must write no file (tflog only).
	Start("read", "freee", "company_profile", "1", "s", "", nil).
		Finish(context.Background(), "1", nil)
}

func TestActorOverrideElseUserHost(t *testing.T) {
	t.Setenv("TPB_ACTOR", "alice")
	if got := Actor(); got != "alice" {
		t.Fatalf("Actor with TPB_ACTOR = %q, want alice", got)
	}
	t.Setenv("TPB_ACTOR", "")
	if got := Actor(); got == "" || got == "@" {
		t.Fatalf("Actor fallback = %q, want user@host", got)
	}
}

func readRecords(t *testing.T, path string) []Record {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []Record
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("bad JSONL line %q: %v", sc.Text(), err)
		}
		out = append(out, r)
	}
	return out
}
