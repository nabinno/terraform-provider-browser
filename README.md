# terraform-provider-browser

Manage the configuration of SaaS that expose **no admin API** with Terraform,
by driving a real, already-signed-in browser instead of calling HTTP.

Each managed resource's Create / Read / Update / Delete is executed as a short
sequence of browser steps (navigate, fill, click, read back) described
declaratively in a per-SaaS **adapter**. The browser is the user's own Chrome,
reached over CDP through [`cb`](https://github.com/nabinno/agent-skills/tree/main/skills/agent-browser/agent-browser-current-browser)
(agent-browser-current-browser), so existing login state is reused and no new
credentials are stored.

> Status: **early, but working for read/import.** Builds with Go 1.22. The
> read path is verified end-to-end: with Terraform 1.5.7 (`dev_overrides`),
> `terraform import browser_resource.x freee/company_profile/<id>` and
> `terraform plan` drive cb against live freee and populate/refresh state.
> Write verbs (fill/click/select) are implemented but not yet exercised through
> an `apply`; drift semantics and more adapters are next. Needs a modern Go
> toolchain and a browser with remote debugging approved (see cb).

## Why

- SaaS that is "UI only" can't be put under IaC with existing providers, so its
  settings stay manual — poor change management, inventory, and audit trail.
- A browser-driven provider closes that gap: settings are declared, drift is
  detected by reading the UI back, and every change lands in git history and the
  plan/apply pipeline.
- It reuses the browser's login, so it stores no secrets and doesn't multiply
  shared accounts.

## How it fits together

```
Terraform core ── terraform-provider-browser (engine, this repo) ── cb ── your Chrome (CDP)
                          │
                          └── adapters_dir/<saas>/    (manifest.yaml + resources/*.yaml)
                                 │  lives in YOUR repo, not here
                                 └── seeded by copying a reference adapter,
                                     then kept working by the adapter skills.
```

- **Engine (this repo):** a generic provider. It does not hard-code any SaaS and
  it ships no adapters of its own; it loads them at runtime from a single
  `adapters_dir` and interprets their steps. The only adapter material under
  version control here is `adapters/sdk/` (the shared contract) — see
  `docs/ADAPTER-FORMAT.md`.
- **Adapters live in your repo.** One directory per SaaS
  (`manifest.yaml` + `resources/<type>.yaml`). Because the right selectors and
  flows differ per account/plan/locale and drift as the UI changes, the base is
  **yours to own**: keep adapters next to your `.tf`/state, point `adapters_dir`
  at them. Reference examples (e.g. `freee`) ship under
  [`examples/adapters/`](examples/adapters/) — copy what you need into your own
  repo and adjust.
- **Skills:** adapters are produced by the adapter-generator skill and kept
  working by the adapter-maintainer skill (both under nabinno/agent-skills at
  `skills/terraform-provider-browser/`).

## Usage sketch

See `examples/main.tf`, a self-contained example that loads the bundled
`examples/adapters/freee`. For your own setup, seed your repo's `adapters/` from
a reference adapter and own it there:

```sh
# copy the adapter you need into your own repo and own it there:
cp -r examples/adapters/freee adapters/freee
```

```hcl
provider "browser" {
  adapters_dir = "./adapters"   # YOUR repo's adapters, not this provider's
  session      = "cb-xxxx"      # a cb session you created with `cb new`
}

resource "browser_resource" "accounting_role" {
  adapter = "freee"
  type    = "permission_role"
  input = {
    name        = "経理担当"
    permissions = jsonencode(["deals.read", "deals.approve"])
  }
  lifecycle { prevent_destroy = true }   # irreversible UI actions are gated
}
```

For keeping adapters in your own Terraform-management repo (a
`terraform/environment/<category>/<resource>.tf` layout with adapters under
`terraform/adapters/`), see [`examples/control-repo/`](examples/control-repo/).

## Safety

- Irreversible / money / governance actions carry `guard: confirm` in the
  adapter and are refused on apply unless `TPB_CONFIRM_DESTROY=1` is set.
- No credentials are held by the provider; it reuses the browser session.
- The adapter, the state (UI-read values), and the plan/apply form the audit
  trail.
- `cb` scoping (profile / tab group) bounds the blast radius. Note that the CDP
  connection can technically control the whole browser — scoping is a guardrail
  against mistakes, not a security boundary.

## License

MIT. See `LICENSE`.
