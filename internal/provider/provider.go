// Package provider wires the browser provider into the Terraform plugin
// framework. It exposes a single generic resource, browser_resource, that
// interprets adapters at runtime (see docs/ADAPTER-FORMAT.md). The provider and
// cb hold no SaaS-specific knowledge — adapters do.
//
// Built on terraform-plugin-framework v1.x; verified via terraform import/plan
// against the freee company_profile adapter.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/nabinno/terraform-provider-browser/internal/resource"
)

type providerModel struct {
	AdaptersDir types.String `tfsdk:"adapters_dir"`
	Session     types.String `tfsdk:"session"`
	Profile     types.String `tfsdk:"profile"`
	CBScript    types.String `tfsdk:"cb_script"`
	AuditLog    types.String `tfsdk:"audit_log"`
}

type browserProvider struct {
	cfg resource.Config
}

// New is the factory handed to providerserver.Serve.
func New() provider.Provider { return &browserProvider{} }

func (p *browserProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "browser"
}

func (p *browserProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"adapters_dir": schema.StringAttribute{Required: true},
			"session":      schema.StringAttribute{Optional: true},
			"profile":      schema.StringAttribute{Optional: true},
			"cb_script":    schema.StringAttribute{Optional: true},
			"audit_log":    schema.StringAttribute{Optional: true},
		},
	}
}

func (p *browserProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	// `session` is a fixed-name cb session (e.g. cb-tf-freee); `cb ensure
	// <session> …` reuses it if alive or creates it, so the provider reattaches
	// across runs by name. SaaS-tenant exclusion and the operation audit log are
	// the provider's responsibility, not cb's.
	var pm providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &pm)...)
	if resp.Diagnostics.HasError() {
		return
	}
	cb := pm.CBScript.ValueString()
	if cb == "" {
		cb = "cb" // rely on PATH; most setups pass an absolute path.
	}
	auditLog := pm.AuditLog.ValueString()
	if auditLog == "" {
		auditLog = os.Getenv("TPB_AUDIT_LOG")
	}
	p.cfg = resource.Config{
		AdaptersDir: pm.AdaptersDir.ValueString(),
		Session:     pm.Session.ValueString(),
		Profile:     pm.Profile.ValueString(),
		CBScript:    cb,
		AuditLog:    auditLog,
	}
	resp.ResourceData = &p.cfg
}

func (p *browserProvider) Resources(_ context.Context) []func() fwresource.Resource {
	return []func() fwresource.Resource{resource.NewBrowserResource}
}

func (p *browserProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}
