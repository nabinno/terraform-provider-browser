# Example usage of terraform-provider-browser.
#
# Prereqs:
#   1. Chrome with remote debugging approved, cb-bridge loaded (see the
#      agent-browser-current-browser skill).
#   2. A stable cb session. Use the fixed-name, idempotent form so the provider
#      reattaches to the same tab across runs:
#          cb ensure cb-tf-freee --own-group "Terraform freee" --profile Work
#      Put that name in `session` below. (`cb ensure` reuses the session if its
#      daemon is alive, else creates it under that exact name.)
#   3. Signed in to freee in that Chrome profile.
#   4. Adapters. This file is self-contained: adapters_dir points at the bundled
#      examples/adapters here so `terraform plan` works out of the box. In your
#      own setup, the provider ships no adapters — copy the one you need into
#      your repo and own it there:
#          cp -r examples/adapters/freee ./adapters/freee
#      then adjust its selectors to your live UI (adapter-generator/-maintainer
#      skills) and point adapters_dir at YOUR adapters.

terraform {
  required_providers {
    browser = {
      source = "nabinno/browser"
    }
  }
}

provider "browser" {
  adapters_dir = "${path.module}/adapters" # YOUR adapters (copied from the reference repo)
  session      = "cb-tf-freee"             # from `cb ensure cb-tf-freee …`
  profile      = "Work"                    # optional cb scope
}

resource "browser_resource" "accounting_role" {
  adapter = "freee"
  type    = "permission_role"

  input = {
    name        = "経理担当"
    description = "債務支払の確認・承認"
    permissions = jsonencode(["deals.read", "deals.approve"])
  }

  # Role deletion is irreversible; block destroy and require the explicit
  # TPB_CONFIRM_DESTROY=1 gate even for replacement.
  lifecycle {
    prevent_destroy = true
  }
}

# Read-only values the UI filled in (e.g. member_count) come back in `output`.
output "accounting_role_members" {
  value = browser_resource.accounting_role.output["member_count"]
}

# Importing an existing role instead of creating one:
#   terraform import browser_resource.accounting_role freee/permission_role/123
