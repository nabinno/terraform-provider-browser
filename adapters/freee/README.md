# freee adapter — scope (API vs admin-screen-only)

The hybrid rule: **if freee exposes a setting via its API, manage it with the API
(or the freee MCP), not this adapter.** The adapter is only for configuration
that has *no write API* and lives solely in the admin screens.

Derived from `freee_api_list_paths` (freee MCP) on 2026-12-09.

## Manage via API — NOT adapter targets

- 会計マスタ: `account_items`, `partners`, `sections`, `tags`, `items` (full CRUD).
- 取引・申請: `deals`, `approval_requests`, `expense_applications`, `payment_requests`.
- **IT管理** (`/hub/it_management/*`): applications, application_accounts, assets,
  members, departments, positions, employment_types (full CRUD). The SaaS/device
  inventory is API-backed — use the API.
- 人事労務: `groups`, `positions`, employee rules (full CRUD).

## Status (resources/)

- **`company_profile.yaml` — VERIFIED.** 事業所の基本情報 (`/company/edit`).
  Selectors, the Rails form `#edit_company`, the id source
  (`window.freee.companyId`) and all 10 read fields were confirmed by live
  read-only exploration; read/import and a (reverted) apply both work. First
  working freee adapter. `companies` API is GET-only, so this is admin-only.
- **`permission_role.yaml` — UNVERIFIED placeholder.** Member/permission
  management is absent on some plans (solo/standard); verify on a plan that has
  it (multi-member) before use.

## Admin-screen-only — adapter candidates

- **メンバーの権限（権限ロール）** — the accounting API exposes only
  `GET /api/1/users` and `GET /api/1/users/capabilities`; there is **no API to
  create/update roles or member permissions**. Governance-relevant (ITGC / ID
  棚卸). Needs a plan with member management to verify
  (`resources/permission_role.yaml`, currently an unverified placeholder).
- **承認フロー（approval flow routes）** — `GET /api/1/approval_flow_routes` and
  the HR `GET /api/v1/approval_flow_routes` are **read-only**; there is no write
  API. A natural *hybrid* resource: `read`/`import` could use the API (GET
  exists) while `create`/`update` use the browser.
- 事業所の各種設定（会計初期設定・通知・連携など）that have no API.
