# adapters/

Your TPB adapters live here, one directory per SaaS:

```
adapters/<saas>/
  manifest.yaml          # adapter: <key>, base_url, version
  resources/<type>.yaml  # one Resource per file
  tests/
```

Seed from the provider's reference examples and own them here (then adjust the
selectors to your live UI):

```sh
cp -r <terraform-provider-browser>/examples/adapters/freee freee
```

The provider loads these at runtime via `adapters_dir`
(`../environment/<resource-category>/providers.tf` points here). These YAML
files are the whole definition — the engine holds no SaaS-specific knowledge.
See the provider's `docs/ADAPTER-FORMAT.md` for the format.
