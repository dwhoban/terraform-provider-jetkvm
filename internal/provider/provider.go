package provider

import (
	"context"
	"os"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &jetkvmProvider{}

// New returns the provider factory consumed by main.go.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &jetkvmProvider{version: version}
	}
}

type jetkvmProvider struct {
	version string
}

type jetkvmProviderModel struct {
	Host     types.String `tfsdk:"host"`
	APIToken types.String `tfsdk:"api_token"`
}

func (p *jetkvmProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "jetkvm"
	resp.Version = p.version
}

func (p *jetkvmProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a [JetKVM](https://jetkvm.com) through its JSON-RPC API (`/api/rpc`). " +
			"Needs firmware 0.5.12 or later, with **Settings > Agents and API > Allow agents and API access** on. " +
			"Settings resources need an Admin token.",
		Attributes: map[string]schema.Attribute{
			"host": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Address of the JetKVM, such as `http://10.0.0.5` or `jetkvm.local`. " +
					"`http://` is added when no scheme is given. May also be set with the `JETKVM_API_HOST` environment variable.",
			},
			"api_token": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "API token (`jk_...`) from **Settings > Agents and API > Create API token**. " +
					"May also be set with the `JETKVM_API_TOKEN` environment variable.",
			},
		},
	}
}

func (p *jetkvmProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config jetkvmProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Values wired to other resources' outputs are unknown during planning;
	// treating them as empty would silently mis-authenticate.
	if config.Host.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Unknown host",
			"host depends on a value known only after apply. Set a static value or use the JETKVM_API_HOST environment variable.",
		)
	}
	if config.APIToken.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_token"),
			"Unknown API token",
			"api_token depends on a value known only after apply. Set a static value or use the JETKVM_API_TOKEN environment variable.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	// Explicit configuration wins; environment variables are the fallback.
	host := config.Host.ValueString()
	if host == "" {
		host = os.Getenv("JETKVM_API_HOST")
	}
	apiToken := config.APIToken.ValueString()
	if apiToken == "" {
		apiToken = os.Getenv("JETKVM_API_TOKEN")
	}

	if host == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Missing host",
			"Set host in the provider block or export JETKVM_API_HOST.",
		)
	}
	if apiToken == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_token"),
			"Missing API token",
			"Set api_token in the provider block or export JETKVM_API_TOKEN.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	c := client.New(host, apiToken)
	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *jetkvmProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewNetworkSettingsResource,
		NewAccessResource,
		NewTLSResource,
		NewUpdatesResource,
		NewLogLevelResource,
		NewTailscaleResource,
		NewWireguardResource,
		NewNetbirdResource,
		NewMQTTResource,
		NewCloudResource,
	}
}

func (p *jetkvmProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewDeviceDataSource,
	}
}
