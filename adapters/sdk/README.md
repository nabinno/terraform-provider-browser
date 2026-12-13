# adapters/sdk

Shared contract for all adapters — the authoritative spec is
[`../../docs/ADAPTER-FORMAT.md`](../../docs/ADAPTER-FORMAT.md).

This is the **only** adapter material under version control in the engine: it is
generic and ships no adapters of its own. You own your adapters in your own repo
and point `adapters_dir` at them; reference examples live under
`examples/adapters/` (copy and adjust).

An adapter is a directory (in *your* `adapters_dir`):

```
<adapters_dir>/<saas>/
  manifest.yaml          # adapter: <key>, base_url, version
  resources/<type>.yaml  # one Resource per file (schema/id/read/create/update/delete/import)
  tests/                 # fixtures and golden read output for the maintainer skill
```

This `sdk/` folder is reserved for material shared across adapters as the set
grows: JSON Schemas to validate `manifest.yaml` / `resources/*.yaml`, common
step snippets, and (later) the typed-codegen templates that turn an adapter
into dedicated Terraform resources. It is skipped by the adapter loader.

Lifecycle convention:

- **Create** applies the declared setting to the (often pre-existing) screen.
- **Delete** with no `delete:` block = release from Terraform management only
  (drop from state; the SaaS is untouched). A `delete:` block means a genuinely
  destructive action and must carry `guard: confirm`.
