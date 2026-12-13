# freee 事業所の基本情報 — admin-UI only (the accounting API is GET-only for
# company info). adapter/type select terraform/adapters/freee/resources/
# company_profile.yaml; the engine runs its steps via cb.
resource "browser_resource" "company_profile" {
  adapter = "freee"
  type    = "company_profile"

  input = {
    display_name = "Example Co."
    zipcode      = "1000001"
  }
}

# Read-only values the UI filled in come back in `output`.
output "company_display_name" {
  value = browser_resource.company_profile.output["display_name"]
}

# A second resource type under the same adapter would be another file here, e.g.
# permission_role.tf with adapter="freee" type="permission_role" (that adapter
# is an unverified placeholder until checked on a plan with member management).
#
# Import an existing setting instead of declaring it fresh:
#   terraform import browser_resource.company_profile freee/company_profile/<id>
