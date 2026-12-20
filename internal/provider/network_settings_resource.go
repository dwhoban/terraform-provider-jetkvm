package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.ResourceWithConfigure   = &networkSettingsResource{}
	_ resource.ResourceWithImportState = &networkSettingsResource{}
	_ resource.ResourceWithModifyPlan  = &networkSettingsResource{}
)

// How long to wait for the JetKVM to come back after a reboot.
var (
	rebootSettle  = 15 * time.Second
	rebootTimeout = 5 * time.Minute
	rebootPoll    = 5 * time.Second
)

// NewNetworkSettingsResource returns the jetkvm_network_settings resource.
func NewNetworkSettingsResource() resource.Resource {
	return &networkSettingsResource{}
}

type networkSettingsResource struct {
	client *client.Client
}

func (r *networkSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_settings"
}

func optStringAttr(desc string, oneOf ...string) schema.StringAttribute {
	a := schema.StringAttribute{
		Optional:            true,
		Computed:            true,
		MarkdownDescription: desc,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
	if len(oneOf) > 0 {
		a.Validators = []validator.String{stringvalidator.OneOf(oneOf...)}
	}
	return a
}

func optListAttr(desc string, oneOf ...string) schema.ListAttribute {
	a := schema.ListAttribute{
		Optional:            true,
		Computed:            true,
		ElementType:         types.StringType,
		MarkdownDescription: desc,
		PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
	}
	if len(oneOf) > 0 {
		a.Validators = []validator.List{listvalidator.ValueStringsAre(stringvalidator.OneOf(oneOf...))}
	}
	return a
}

func (r *networkSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages the network settings of the JetKVM (`getNetworkSettings` / `setNetworkSettings`). " +
			"There is one per device: creating it takes over the current settings, and destroying it only removes it from state. " +
			"Attributes left out of the configuration keep their current values on the device.\n\n" +
			"~> **Reboots.** The JetKVM reboots to apply a change of `dhcp_client` or `ipv4_mode`, of `ipv4_static` while `ipv4_mode` is `static`, " +
			"or of `ipv6_mode` while `dhcp_client` is `udhcpc`. The plan shows a warning first. Apply waits for the device to come back. " +
			"If the device moves to a new static address, update the provider `host` before the next run.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Device ID of the JetKVM.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"dhcp_client": optStringAttr("DHCP client: `jetdhcpc` or `udhcpc`.", "jetdhcpc", "udhcpc"),
			"hostname":    optStringAttr("Hostname of the JetKVM."),
			"domain":      optStringAttr("DNS domain of the JetKVM."),
			"http_proxy": func() schema.StringAttribute {
				a := optStringAttr("HTTP proxy URL for outgoing connections, such as `http://user:pass@proxy:3128`.")
				a.Sensitive = true
				return a
			}(),
			"ipv4_mode": optStringAttr("IPv4 mode: `dhcp`, `static` or `disabled`.", "dhcp", "static", "disabled"),
			"ipv4_static": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Static IPv4 settings. Required when `ipv4_mode` is `static`. The device keeps them while in other modes.",
				PlanModifiers:       []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Attributes: map[string]schema.Attribute{
					"address": schema.StringAttribute{Required: true, MarkdownDescription: "IPv4 address."},
					"netmask": schema.StringAttribute{Required: true, MarkdownDescription: "Netmask, such as `255.255.255.0`."},
					"gateway": schema.StringAttribute{Optional: true, MarkdownDescription: "Default gateway."},
					"dns": schema.ListAttribute{
						Optional:            true,
						ElementType:         types.StringType,
						MarkdownDescription: "DNS servers.",
					},
				},
			},
			"ipv6_mode": optStringAttr("IPv6 mode: `slaac`, `dhcpv6`, `slaac_and_dhcpv6`, `static`, `link_local` or `disabled`.",
				"slaac", "dhcpv6", "slaac_and_dhcpv6", "static", "link_local", "disabled"),
			"ipv6_static": schema.SingleNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Static IPv6 settings. Required when `ipv6_mode` is `static`.",
				PlanModifiers:       []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
				Attributes: map[string]schema.Attribute{
					"prefix":  schema.StringAttribute{Required: true, MarkdownDescription: "Address with prefix length, such as `2001:db8::5/64`."},
					"gateway": schema.StringAttribute{Optional: true, MarkdownDescription: "Default gateway. The device requires it in `static` mode."},
					"dns": schema.ListAttribute{
						Optional:            true,
						ElementType:         types.StringType,
						MarkdownDescription: "DNS servers. The device requires them in `static` mode.",
					},
				},
			},
			"lldp_mode":    optStringAttr("LLDP mode: `disabled`, `basic` or `all`.", "disabled", "basic", "all"),
			"lldp_tx_tlvs": optListAttr("LLDP TLVs to send: `chassis`, `port`, `system`, `vlan`.", "chassis", "port", "system", "vlan"),
			"mdns_mode":    optStringAttr("mDNS mode: `disabled`, `auto`, `ipv4_only` or `ipv6_only`.", "disabled", "auto", "ipv4_only", "ipv6_only"),
			"time_sync_mode": optStringAttr("Time sync mode: `ntp_only`, `ntp_and_http`, `http_only` or `custom`.",
				"ntp_only", "ntp_and_http", "http_only", "custom"),
			"time_sync_ordering": optListAttr("Time sources in order of use: `http`, `ntp`, `ntp_dhcp`, `ntp_user_provided`, `http_user_provided`.",
				"http", "ntp", "ntp_dhcp", "ntp_user_provided", "http_user_provided"),
			"time_sync_disable_fallback": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Do not fall back to the built-in time sources.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"time_sync_parallel": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Number of time sources queried in parallel.",
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"time_sync_ntp_servers": optListAttr("NTP servers for the `ntp_user_provided` source."),
			"time_sync_http_urls":   optListAttr("HTTP URLs for the `http_user_provided` source."),
		},
	}
}

func (r *networkSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T.", req.ProviderData))
		return
	}
	r.client = c
}

// getCurrent returns the device's settings as raw JSON (to keep unknown
// fields) and decoded.
func (r *networkSettingsResource) getCurrent(ctx context.Context) (map[string]json.RawMessage, networkWire, error) {
	var raw map[string]json.RawMessage
	if err := r.client.Call(ctx, "getNetworkSettings", nil, &raw); err != nil {
		return nil, networkWire{}, err
	}
	w, err := decodeWire(raw)
	return raw, w, err
}

func decodeWire(raw map[string]json.RawMessage) (networkWire, error) {
	var w networkWire
	b, err := json.Marshal(raw)
	if err != nil {
		return w, err
	}
	err = json.Unmarshal(b, &w)
	return w, err
}

// desired returns the settings that applying plan would send, merged and decoded.
func (r *networkSettingsResource) desired(ctx context.Context, plan networkSettingsModel, current map[string]json.RawMessage) (map[string]json.RawMessage, networkWire, diag.Diagnostics) {
	overlay, diags := plan.toWire(ctx)
	if diags.HasError() {
		return nil, networkWire{}, diags
	}
	merged, err := mergeSettings(current, overlay)
	if err != nil {
		diags.AddError("Unable to build network settings", err.Error())
		return nil, networkWire{}, diags
	}
	w, err := decodeWire(merged)
	if err != nil {
		diags.AddError("Unable to build network settings", err.Error())
	}
	return merged, w, diags
}

func (r *networkSettingsResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil {
		return // destroy, or provider not configured yet
	}
	var plan networkSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	raw, current, err := r.getCurrent(ctx)
	if err != nil {
		// Planning should not fail only because the warning cannot be computed.
		return
	}
	_, want, diags := r.desired(ctx, plan, raw)
	if diags.HasError() {
		return
	}
	if reason := rebootReason(current, want); reason != "" {
		resp.Diagnostics.AddWarning("The JetKVM will reboot",
			fmt.Sprintf("Applying jetkvm_network_settings reboots the JetKVM because %s. Apply waits for the device to come back.", reason))
	}
	if addr := newStaticAddress(current, want); addr != "" {
		resp.Diagnostics.AddAttributeWarning(path.Root("ipv4_static").AtName("address"), "The JetKVM will move to a new address",
			fmt.Sprintf("After apply the JetKVM answers at %s. If the provider host uses the old address, change host to %s before the next run.", addr, addr))
	}
}

func (r *networkSettingsResource) apply(ctx context.Context, plan networkSettingsModel, diags *diag.Diagnostics) (networkSettingsModel, bool) {
	raw, current, err := r.getCurrent(ctx)
	if err != nil {
		diags.AddError("Unable to read network settings", err.Error())
		return plan, false
	}
	merged, want, d := r.desired(ctx, plan, raw)
	diags.Append(d...)
	if diags.HasError() {
		return plan, false
	}
	reboot := rebootReason(current, want) != ""
	newAddr := newStaticAddress(current, want)

	var id string
	if err := r.client.Call(ctx, "getDeviceID", nil, &id); err != nil {
		diags.AddError("Unable to read device ID", err.Error())
		return plan, false
	}

	var result networkWire
	err = r.client.Call(ctx, "setNetworkSettings", map[string]any{"settings": merged}, &result)
	var rpcErr *client.RPCError
	switch {
	case err == nil:
	case reboot && !errors.As(err, &rpcErr):
		// The device rebooted before it answered. That is expected here.
		result = want
	default:
		diags.AddError("Unable to set network settings", err.Error())
		return plan, false
	}

	if reboot {
		if newAddr != "" {
			diags.AddWarning("The JetKVM moved to a new address",
				fmt.Sprintf("The JetKVM is rebooting and will answer at %s. Change the provider host to %s before the next run.", newAddr, newAddr))
		} else if err := r.waitForDevice(ctx); err != nil {
			diags.AddWarning("The JetKVM did not come back after rebooting",
				fmt.Sprintf("The settings were sent, but the device did not answer within %s: %s. Run terraform refresh once it is back.", rebootTimeout, err))
		} else if _, back, err := r.getCurrent(ctx); err == nil {
			result = back
		}
	}

	state, d := fromWire(ctx, id, result)
	diags.Append(d...)
	return state, !diags.HasError()
}

func (r *networkSettingsResource) waitForDevice(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, rebootTimeout)
	defer cancel()
	select {
	case <-time.After(rebootSettle):
	case <-ctx.Done():
		return ctx.Err()
	}
	for {
		var id string
		err := r.client.Call(ctx, "getDeviceID", nil, &id)
		if err == nil {
			return nil
		}
		select {
		case <-time.After(rebootPoll):
		case <-ctx.Done():
			return err
		}
	}
}

func (r *networkSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan networkSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, ok := r.apply(ctx, plan, &resp.Diagnostics)
	if ok {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *networkSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan networkSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	state, ok := r.apply(ctx, plan, &resp.Diagnostics)
	if ok {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

func (r *networkSettingsResource) Read(ctx context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	var id string
	if err := r.client.Call(ctx, "getDeviceID", nil, &id); err != nil {
		resp.Diagnostics.AddError("Unable to read device ID", err.Error())
		return
	}
	_, current, err := r.getCurrent(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read network settings", err.Error())
		return
	}
	state, diags := fromWire(ctx, id, current)
	resp.Diagnostics.Append(diags...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
	}
}

// Delete leaves the device as it is: network settings cannot be removed.
func (r *networkSettingsResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Network settings left on the JetKVM",
		"jetkvm_network_settings was removed from the Terraform state. The settings on the device did not change.")
}

// ImportState accepts any ID, such as the device ID; Read replaces it.
func (r *networkSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
