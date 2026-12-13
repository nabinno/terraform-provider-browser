# Adapter format

An **adapter** is a directory describing how to manage one SaaS through its web
UI. The provider loads adapters at runtime (no recompile per SaaS) from
`adapters_dir`. The directory name is the adapter key used in
`resource "browser_resource" { adapter = "<key>" }`.

The engine is generic and adapter-agnostic; it ships no adapters of its own.
You own your adapters in your own repo (next to your `.tf` and state) and point
`adapters_dir` at them. Reference examples ship under `examples/adapters/`; copy
one in and adjust it to your account's live UI.

```
<adapters_dir>/<key>/
  manifest.yaml          # adapter: <key>, base_url, version
  resources/<type>.yaml  # one Resource per file; file stem is <type>
  tests/                 # fixtures + golden read output (maintainer skill)
```

Design constraints, in order of priority:

1. **Deterministic.** Prefer stable locators (CSS, role+text) over ephemeral
   accessibility-tree refs (`@eN` change on every snapshot). Read structured
   state back in one `eval` where possible to cut round trips.
2. **Declarative and bounded.** Steps map 1:1 to agent-browser verbs plus a tiny
   expression language (`{{ … }}`) and two control forms (`foreach`, `when`).
   Not Turing-complete — so a human (and the maintainer skill) can review it.
3. **Read is the source of truth.** After create/update, the engine runs `read`
   and stores what the UI actually accepted. Drift = diff between `read` and the
   declared `input`.
4. **Safe by default.** Irreversible operations carry `guard: confirm`.

## manifest.yaml

```yaml
adapter: freee                       # key; must equal the directory name
base_url: https://p.secure.freee.co.jp
version: 1                           # adapter format version
# No credentials. cb reuses the browser's existing login.
```

## resources/<type>.yaml

One file per resource type (the file stem is `<type>`, e.g. `permission_role`):

```yaml
schema: { … }                    # attributes exposed to Terraform
id: { … }                        # how a created resource is identified
read:   [ <step>, … ]
create: [ <step>, … ]
update: [ <step>, … ]
delete: { guard: confirm, steps: [ <step>, … ] }   # omit = release-only (see Lifecycle)
import: { ref: read }            # usually just reuse read
list:   [ <step>, … ]            # optional: enumerate for bulk import
```

## schema

Each attribute declares its Terraform type and role. Types: `string`, `bool`,
`number`, `list(string)`, `map(string)`. Roles: `required`, `optional`,
`computed` (read-only, filled by `read`).

```yaml
schema:
  name:        { type: string,       required: true }
  description: { type: string,       optional: true }
  permissions: { type: list(string), optional: true }
  member_count:{ type: number,       computed: true }   # read-only
```

In Terraform, these are passed through the `input` map (declared attrs) and read
back into the `output` map (all attrs, including computed). See
`examples/main.tf`.

## id strategy

How the engine learns the stable identifier of a resource after `create`, so it
can `read`/`update`/`delete` it later. The id is stored in Terraform state.

```yaml
id:
  from: url                 # url | element | eval
  pattern: "/roles/(\\d+)"  # for from: url  — first capture group is the id
# from: element → selector + attr
#   from: element
#   selector: "[data-role-id]"
#   attr: "data-role-id"
# from: eval → js returning a string
#   from: eval
#   js: "document.querySelector('#role').dataset.id"
```

## Steps

A step is a single-key map: the key is the verb, the value its args. Verbs map
to agent-browser commands (driven via `cb`). Selectors are CSS by default;
`text=…` and `role=…` are also accepted. **Never use `@eN` refs** — they are not
stable across snapshots.

| Verb | Args | Meaning |
|---|---|---|
| `open` | `"<url>"` | Navigate (templated). |
| `wait` | `{ selector, timeout_ms }` or `"<ms>"` | Wait for element or time. |
| `click` | `{ selector }` | Click. |
| `fill` | `{ selector, text }` | Clear and fill. |
| `type` | `{ selector, text }` | Type (append). |
| `select` | `{ selector, value }` | Select option by value/label. |
| `check` / `uncheck` | `{ selector }` | Checkbox. |
| `press` | `"<key>"` | Key press (e.g. `Enter`). |
| `get` | `{ name, from, selector }` | Read one attr into output. `from`: `value`\|`text`\|`attr:<name>`. |
| `eval` | `{ name, js }` | Run JS; assign its (JSON) return to output `name`. Preferred for multi-field reads. |
| `screenshot` | `{ path }` | Debug aid. |
| `assert` | `{ selector }` or `{ js }` | Fail the step if not visible / falsy (e.g. confirm a success flash). |

### Control forms

```yaml
- foreach: "{{input.permissions}}"   # iterate a list; binds {{item}} (and {{index}})
  do:
    - check: { selector: ".perm[value='{{item}}']" }

- when: "{{input.description}}"       # run only if truthy
  do:
    - fill: { selector: "#role_desc", text: "{{input.description}}" }
```

## Template expressions

`{{ … }}` is substituted before a step runs. Available:

- `{{base_url}}` — the adapter's base_url.
- `{{id}}` — this resource's id (from state).
- `{{input.<attr>}}` — a declared input attribute.
- `{{item}}`, `{{index}}` — inside `foreach`.

No arithmetic, no function calls. Keep logic in the step structure, not the
template. If a value needs shaping, compute it in `eval` on the page.

## Operations and the engine contract

For a resource of type `<type>`:

- **create** → run `create` steps → resolve `id` → run `read` → store output+id.
- **read** (every plan) → run `read` steps → store output. Terraform diffs
  output vs. the declared `input` to show drift.
- **update** → run `update` steps (overwrite with declared values; idempotent) →
  run `read`.
- **delete** → **lifecycle nuance:** SaaS settings usually pre-exist and can't be
  "deleted". If a resource has **no `delete:` block**, `terraform destroy` only
  **releases it from management** (drops it from state) and leaves the SaaS
  untouched. If `delete:` *is* defined, it is a genuinely destructive action: it
  must carry `guard: confirm`, and with `TPB_CONFIRM_DESTROY` unset the engine
  **refuses** rather than running the steps. (Create = apply the setting.)
- **import** (`terraform import browser_resource.x <adapter>/<type>/<id>`) → run
  `import` (usually `ref: read`) to populate state from existing UI config.
- **list** (optional) → enumerate ids for bulk import tooling.

The engine drives the browser through `cb`:

- One cb session per provider run, pinned to a background tab, scoped to a
  profile/group. The engine prefers a single batched invocation per operation
  (`cb <session> script -f steps.jsonl`, planned) and falls back to one
  `cb <session> <verb>` per step.
- `read` steps' `get`/`eval` results are collected into the resource's `output`.

## Worked example

See the `freee` adapter under `examples/adapters/freee/`:
`resources/company_profile.yaml` (verified read/import + apply) and
`resources/permission_role.yaml` (a fuller skeleton covering `read`, `create`,
`update`, a guarded `delete`, and `import`), with adapter metadata in
`manifest.yaml`.
