# Example: adapters in your own Terraform control-repo

This shows how to keep terraform-provider-browser adapters **in your own
Terraform-management repo**, alongside your `.tf`, and point the provider at
them. The engine ships no adapters; you own them here.

## Layout

```
<your-terraform-repo>/
  terraform/
    adapters/                          # TPB adapters (one dir per SaaS; environment-independent)
      freee/
        manifest.yaml                  # adapter: freee / base_url / version
        resources/
          company_profile.yaml         # type = company_profile
          permission_role.yaml         # type = permission_role
        tests/
      slack/                           # add a SaaS = add a directory
        manifest.yaml
        resources/
          retention_policy.yaml
    environment/
      <resource-category>/             # a root module — run terraform here
        providers.tf                   # provider "browser" { adapters_dir = … }
        <resource>.tf                  # resource "browser_resource" … adapter/type
```

This mirrors a common `terraform/environment/<resource-category>/<resource>.tf`
convention. The `.tf` path taxonomy is entirely yours — it does **not** affect
which adapter runs (see "How resolution works" below).

This directory is a runnable skeleton of that layout for one SaaS (`freee`).

## Seed the adapters

The engine ships reference adapters under the provider repo's
`examples/adapters/`. Copy the one you need into `terraform/adapters/` and own
it (then adjust its selectors to your live UI with the adapter-generator /
-maintainer skills):

```sh
cp -r <terraform-provider-browser>/examples/adapters/freee terraform/adapters/freee
```

## Run

```sh
terraform -chdir=terraform/environment/freee init
terraform -chdir=terraform/environment/freee plan
```

## How resolution works

Only two things decide which adapter runs — never the `.tf` file's path:

1. `adapters_dir` (provider) — the directory that holds the `<adapter>/`
   subdirectories. Here it is `${path.root}/../../adapters`, i.e.
   `terraform/adapters`, because terraform runs in the environment module two
   levels below it.
2. `adapter` / `type` (resource) — select
   `<adapters_dir>/<adapter>/resources/<type>.yaml`.

```
terraform -chdir=terraform/environment/freee plan
  └ provider "browser": adapters_dir = <repo>/terraform/adapters
      resource browser_resource.company_profile
        adapter = "freee"           -> <repo>/terraform/adapters/freee/manifest.yaml
        type    = "company_profile" -> …/freee/resources/company_profile.yaml
        -> the engine interprets that resource's read/create/… steps and drives
           your current Chrome through cb.
```

## Notes

- **Run unit = the environment directory** (a root module), so `path.root` is
  that directory and `../../adapters` reaches `terraform/adapters`. If you use a
  single root module instead, adjust the relative depth, or pass an absolute
  path via `variable "adapters_dir"` + `-var` / `TF_VAR_adapters_dir`.
- **`adapters/` is environment-independent.** Express environment differences
  (which company, which browser profile) through each root module's `input` and
  `session`/`profile`, and share the adapter definitions.
- **A `provider "browser"` block lives in each root module** that uses
  `browser_resource`. If the config is identical, a small `providers.tf` per
  environment (or a symlink) keeps it DRY.
- **Add a SaaS** = add `terraform/adapters/<saas>/` and write `.tf` under
  `terraform/environment/<…>/`. The engine does not change.
