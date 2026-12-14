terraform {
  required_providers {
    browser = {
      source = "nabinno/browser"
    }
  }
}

provider "browser" {
  # adapters/ live two levels up from this environment module. Run terraform
  # from this directory, e.g.:
  #   terraform -chdir=terraform/environment/freee plan
  adapters_dir = "${path.root}/../../adapters"
  session      = "cb-tf-freee" # from `cb ensure cb-tf-freee …`
  profile      = "Work"        # optional cb scope

  # Optional: append one JSON line per operation (who/when/which/outcome).
  # Or set TPB_AUDIT_LOG. TPB_ACTOR sets the actor, else user@host.
  # audit_log = "${path.root}/tpb-audit.jsonl"
}
