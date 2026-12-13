// Package resource implements browser_resource: one generic managed resource
// whose CRUD is executed by the adapter engine against the browser.
//
// Lifecycle note: SaaS admin settings often pre-exist and
// cannot truly be "created" or "deleted". So:
//   - Create = apply the declared setting to the existing screen (uses the
//     update steps when the adapter defines no create steps).
//   - Delete = release from Terraform management (drop from state) WITHOUT
//     changing the SaaS, UNLESS the adapter defines explicit delete.steps
//     (a genuinely destructive op), which are then gated by guard: confirm.
package resource

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/nabinno/terraform-provider-browser/internal/adapter"
	"github.com/nabinno/terraform-provider-browser/internal/audit"
	"github.com/nabinno/terraform-provider-browser/internal/browser"
	"github.com/nabinno/terraform-provider-browser/internal/lock"
)

// errDestroyRefused is returned (and mapped to a diagnostic) when a guarded
// delete runs without TPB_CONFIRM_DESTROY=1.
var errDestroyRefused = errors.New("guarded delete without TPB_CONFIRM_DESTROY=1")

// Config is the provider-level configuration handed to this resource.
type Config struct {
	AdaptersDir string
	Session     string
	Profile     string
	CBScript    string
	AuditLog    string
}

type resourceModel struct {
	Adapter types.String `tfsdk:"adapter"`
	Type    types.String `tfsdk:"type"`
	Input   types.Map    `tfsdk:"input"`
	Output  types.Map    `tfsdk:"output"`
	ID      types.String `tfsdk:"id"`
}

type browserResource struct {
	cfg *Config
}

func NewBrowserResource() fwresource.Resource { return &browserResource{} }

func (r *browserResource) Metadata(_ context.Context, _ fwresource.MetadataRequest, resp *fwresource.MetadataResponse) {
	resp.TypeName = "browser_resource"
}

func (r *browserResource) Schema(_ context.Context, _ fwresource.SchemaRequest, resp *fwresource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"adapter": schema.StringAttribute{Required: true},
			"type":    schema.StringAttribute{Required: true},
			"input":   schema.MapAttribute{ElementType: stringType(), Optional: true},
			"output":  schema.MapAttribute{ElementType: stringType(), Computed: true},
			"id":      schema.StringAttribute{Computed: true},
		},
	}
}

func (r *browserResource) Configure(_ context.Context, req fwresource.ConfigureRequest, _ *fwresource.ConfigureResponse) {
	if c, ok := req.ProviderData.(*Config); ok {
		r.cfg = c
	}
}

// engineFor loads the adapter directory and binds an engine to the cb session.
func (r *browserResource) engineFor(adapterKey string) (*adapter.Engine, *adapter.Adapter, error) {
	a, err := adapter.Load(filepath.Join(r.cfg.AdaptersDir, adapterKey))
	if err != nil {
		return nil, nil, err
	}
	e := &adapter.Engine{
		Adapter:        a,
		Browser:        &browser.Client{Script: r.cfg.CBScript, Session: r.cfg.Session, Profile: r.cfg.Profile},
		ConfirmDestroy: os.Getenv("TPB_CONFIRM_DESTROY") == "1",
	}
	return e, a, nil
}

func (r *browserResource) resolve(adapterKey, typ string) (*adapter.Engine, adapter.Resource, bool, error) {
	e, a, err := r.engineFor(adapterKey)
	if err != nil {
		return nil, adapter.Resource{}, false, err
	}
	res, ok := a.Resources[typ]
	return e, res, ok, nil
}

// inputAsAny converts the input Map(String) to the engine's Scope.Input.
func inputAsAny(ctx context.Context, m types.Map) (map[string]any, []error) {
	out := map[string]any{}
	if m.IsNull() || m.IsUnknown() {
		return out, nil
	}
	sm := map[string]string{}
	if diags := m.ElementsAs(ctx, &sm, false); diags.HasError() {
		errs := make([]error, 0, len(diags))
		for _, d := range diags.Errors() {
			errs = append(errs, &diagError{d.Summary() + ": " + d.Detail()})
		}
		return out, errs
	}
	for k, v := range sm {
		out[k] = v
	}
	return out, nil
}

type diagError struct{ s string }

func (e *diagError) Error() string { return e.s }

// outputAsStringMap stringifies engine output for the Map(String) attribute
// (string values pass through; anything else is JSON-encoded).
func outputAsStringMap(o map[string]any) map[string]string {
	r := make(map[string]string, len(o))
	for k, v := range o {
		if s, ok := v.(string); ok {
			r[k] = s
			continue
		}
		b, _ := json.Marshal(v)
		r[k] = string(b)
	}
	return r
}

func (r *browserResource) runAndReadBack(ctx context.Context, e *adapter.Engine, res adapter.Resource, m *resourceModel, steps []adapter.Step) error {
	in, errs := inputAsAny(ctx, m.Input)
	if len(errs) > 0 {
		return errs[0]
	}
	sc := &adapter.Scope{ID: m.ID.ValueString(), Input: in}
	if len(steps) > 0 {
		if err := e.Run(ctx, steps, sc); err != nil {
			return err
		}
	}
	if m.ID.ValueString() == "" && res.ID.From != "" {
		if id, err := e.ResolveID(ctx, res, sc); err == nil {
			sc.ID = id
			m.ID = types.StringValue(id)
		}
	}
	if err := e.Run(ctx, res.Read, sc); err != nil {
		return err
	}
	out, d := types.MapValueFrom(ctx, types.StringType, outputAsStringMap(sc.Output()))
	if d.HasError() {
		return &diagError{"encoding output failed"}
	}
	m.Output = out
	return nil
}

// inputStrings converts the input Map(String) to a plain map for the audit
// record.
func inputStrings(ctx context.Context, m types.Map) map[string]string {
	if m.IsNull() || m.IsUnknown() {
		return nil
	}
	out := map[string]string{}
	_ = m.ElementsAs(ctx, &out, false)
	return out
}

// guardedOp serializes body on the provider's cb session (so Terraform's
// parallel walk can't interleave steps on one tab) and writes an audit record
// around it. It reads m.ID after body so a newly resolved id is recorded.
func (r *browserResource) guardedOp(ctx context.Context, op string, m *resourceModel, body func() error) error {
	release, err := lock.Acquire(r.cfg.Session)
	if err != nil {
		return err
	}
	defer release()
	entry := audit.Start(op, m.Adapter.ValueString(), m.Type.ValueString(),
		m.ID.ValueString(), r.cfg.Session, r.cfg.AuditLog, inputStrings(ctx, m.Input))
	bodyErr := body()
	entry.Finish(ctx, m.ID.ValueString(), bodyErr)
	return bodyErr
}

func (r *browserResource) Create(ctx context.Context, req fwresource.CreateRequest, resp *fwresource.CreateResponse) {
	var m resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	e, res, ok, err := r.resolve(m.Adapter.ValueString(), m.Type.ValueString())
	if err != nil || !ok {
		resp.Diagnostics.AddError("adapter", errOrUnknown(err, m.Type.ValueString()))
		return
	}
	steps := res.Create
	if len(steps) == 0 {
		steps = res.Update // singleton / pre-existing: create == apply
	}
	if err := r.guardedOp(ctx, "create", &m, func() error {
		return r.runAndReadBack(ctx, e, res, &m, steps)
	}); err != nil {
		resp.Diagnostics.AddError("browser create failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *browserResource) Read(ctx context.Context, req fwresource.ReadRequest, resp *fwresource.ReadResponse) {
	var m resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	e, res, ok, err := r.resolve(m.Adapter.ValueString(), m.Type.ValueString())
	if err != nil || !ok {
		resp.Diagnostics.AddError("adapter", errOrUnknown(err, m.Type.ValueString()))
		return
	}
	if err := r.guardedOp(ctx, "read", &m, func() error {
		return r.runAndReadBack(ctx, e, res, &m, nil)
	}); err != nil {
		resp.Diagnostics.AddError("browser read failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *browserResource) Update(ctx context.Context, req fwresource.UpdateRequest, resp *fwresource.UpdateResponse) {
	var m resourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	e, res, ok, err := r.resolve(m.Adapter.ValueString(), m.Type.ValueString())
	if err != nil || !ok {
		resp.Diagnostics.AddError("adapter", errOrUnknown(err, m.Type.ValueString()))
		return
	}
	if err := r.guardedOp(ctx, "update", &m, func() error {
		return r.runAndReadBack(ctx, e, res, &m, res.Update)
	}); err != nil {
		resp.Diagnostics.AddError("browser update failed", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}

func (r *browserResource) Delete(ctx context.Context, req fwresource.DeleteRequest, resp *fwresource.DeleteResponse) {
	var m resourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	e, res, ok, err := r.resolve(m.Adapter.ValueString(), m.Type.ValueString())
	if err != nil || !ok {
		resp.Diagnostics.AddError("adapter", errOrUnknown(err, m.Type.ValueString()))
		return
	}
	// Every destroy attempt is audited, including a release-only (no delete
	// steps) and a guard refusal.
	err = r.guardedOp(ctx, "delete", &m, func() error {
		if len(res.Delete.Steps) == 0 {
			return nil // release-only: the framework drops it from state; SaaS unchanged
		}
		if res.Delete.Guard == "confirm" && !e.ConfirmDestroy {
			return errDestroyRefused
		}
		in, errs := inputAsAny(ctx, m.Input)
		if len(errs) > 0 {
			return errs[0]
		}
		return e.Run(ctx, res.Delete.Steps, &adapter.Scope{ID: m.ID.ValueString(), Input: in})
	})
	switch {
	case errors.Is(err, errDestroyRefused):
		resp.Diagnostics.AddError("destroy refused",
			"this resource has a guarded delete; set TPB_CONFIRM_DESTROY=1 to allow it")
	case err != nil:
		resp.Diagnostics.AddError("browser delete failed", err.Error())
	}
}

// ImportState maps `terraform import` id "<adapter>/<type>/<id>" into state;
// Terraform then calls Read to populate output.
func (r *browserResource) ImportState(ctx context.Context, req fwresource.ImportStateRequest, resp *fwresource.ImportStateResponse) {
	parts := strings.SplitN(req.ID, "/", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		resp.Diagnostics.AddError("invalid import id",
			"expected <adapter>/<type>/<id>, e.g. freee/company_profile/12345")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("adapter"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("type"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
}

func errOrUnknown(err error, typ string) string {
	if err != nil {
		return err.Error()
	}
	return "unknown resource type: " + typ
}
