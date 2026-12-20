package provider

import (
	"context"
	"fmt"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = &deviceDataSource{}

// NewDeviceDataSource returns the jetkvm_device data source.
func NewDeviceDataSource() datasource.DataSource {
	return &deviceDataSource{}
}

type deviceDataSource struct {
	client *client.Client
}

type deviceDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	AppVersion    types.String `tfsdk:"app_version"`
	SystemVersion types.String `tfsdk:"system_version"`
	SKU           types.String `tfsdk:"sku"`
	Capabilities  types.List   `tfsdk:"capabilities"`
}

func (d *deviceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_device"
}

func (d *deviceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Reads the identity, firmware versions and capabilities of the JetKVM.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Device ID (`getDeviceID`).",
			},
			"app_version": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Version of the JetKVM application.",
			},
			"system_version": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Version of the JetKVM system image.",
			},
			"sku": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Hardware SKU, such as `jetkvm-v2`.",
			},
			"capabilities": schema.ListAttribute{
				Computed:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Features the firmware supports, such as `tailscale` or `tls` (`getDeviceCapabilities`).",
			},
		},
	}
}

func (d *deviceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T.", req.ProviderData))
		return
	}
	d.client = c
}

func (d *deviceDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	var (
		id      string
		version struct {
			AppVersion    string `json:"appVersion"`
			SystemVersion string `json:"systemVersion"`
			SKU           string `json:"sku"`
		}
		capabilities []string
	)
	for _, call := range []struct {
		method string
		out    any
	}{
		{"getDeviceID", &id},
		{"getLocalVersion", &version},
		{"getDeviceCapabilities", &capabilities},
	} {
		if err := d.client.Call(ctx, call.method, nil, call.out); err != nil {
			resp.Diagnostics.AddError("Unable to read JetKVM device", err.Error())
			return
		}
	}

	caps, diags := types.ListValueFrom(ctx, types.StringType, capabilities)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, deviceDataSourceModel{
		ID:            types.StringValue(id),
		AppVersion:    types.StringValue(version.AppVersion),
		SystemVersion: types.StringValue(version.SystemVersion),
		SKU:           types.StringValue(version.SKU),
		Capabilities:  caps,
	})...)
}
