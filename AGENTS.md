# Repo rules

Short, enforceable rules distilled from gardening passes. Each one exists
because the mistake happened; most are backed by a mechanical check.

- **Verification status lives in `README.md` only.** Package doc comments and
  YAML comments describe *behavior*, not what has been verified/applied — those
  facts drift and must not be echoed across code. (Pulled a false "write verbs
  not yet exercised via apply" claim that had drifted out of sync.)
- **Build and test on the Go version pinned in `go.mod` / `.go-version`** via
  `make build` / `make test`. Don't rely on a globally-installed `go`. CI's
  `setup-go` uses `go-version-file: go.mod`, so the pin is authoritative.
- **The engine ships no adapters.** Adapters are user-owned; reference examples
  live under `examples/`. A `manifest.yaml` anywhere outside `examples/` fails
  CI (see `.github/workflows/ci.yml`). The only versioned adapter material in
  the engine is `adapters/sdk/` (the shared contract, no manifest).
- **Irreversible UI actions carry `guard: confirm`** in the adapter; the engine
  refuses them on apply unless `TPB_CONFIRM_DESTROY=1` (see
  `internal/resource/resource.go` `Delete`).
- **Every browser-touching CRUD goes through `guardedOp`** (per-session lock +
  audit record). A resource method must not call the engine directly — that
  would let Terraform's parallel walk interleave steps on one tab and skip the
  audit trail.
