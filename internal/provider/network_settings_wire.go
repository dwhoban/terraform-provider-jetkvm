package provider

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// networkWire is the JSON of getNetworkSettings / setNetworkSettings
// (types.NetworkConfig in github.com/jetkvm/kvm). Every field is a pointer so
// that only the fields set in the Terraform plan are written over the device's
// current settings.
type networkWire struct {
	DHCPClient              *string   `json:"dhcp_client,omitempty"`
	Hostname                *string   `json:"hostname,omitempty"`
	HTTPProxy               *string   `json:"http_proxy,omitempty"`
	Domain                  *string   `json:"domain,omitempty"`
	IPv4Mode                *string   `json:"ipv4_mode,omitempty"`
	IPv4Static              *ipv4Wire `json:"ipv4_static,omitempty"`
	IPv6Mode                *string   `json:"ipv6_mode,omitempty"`
	IPv6Static              *ipv6Wire `json:"ipv6_static,omitempty"`
	LLDPMode                *string   `json:"lldp_mode,omitempty"`
	LLDPTxTLVs              *[]string `json:"lldp_tx_tlvs,omitempty"`
	MDNSMode                *string   `json:"mdns_mode,omitempty"`
	TimeSyncMode            *string   `json:"time_sync_mode,omitempty"`
	TimeSyncOrdering        *[]string `json:"time_sync_ordering,omitempty"`
	TimeSyncDisableFallback *bool     `json:"time_sync_disable_fallback,omitempty"`
	TimeSyncParallel        *int64    `json:"time_sync_parallel,omitempty"`
	TimeSyncNTPServers      *[]string `json:"time_sync_ntp_servers,omitempty"`
	TimeSyncHTTPURLs        *[]string `json:"time_sync_http_urls,omitempty"`
}

type ipv4Wire struct {
	Address string   `json:"address,omitempty"`
	Netmask string   `json:"netmask,omitempty"`
	Gateway string   `json:"gateway,omitempty"`
	DNS     []string `json:"dns,omitempty"`
}

type ipv6Wire struct {
	Prefix  string   `json:"prefix,omitempty"`
	Gateway string   `json:"gateway,omitempty"`
	DNS     []string `json:"dns,omitempty"`
}

type networkSettingsModel struct {
	ID                      types.String `tfsdk:"id"`
	DHCPClient              types.String `tfsdk:"dhcp_client"`
	Hostname                types.String `tfsdk:"hostname"`
	HTTPProxy               types.String `tfsdk:"http_proxy"`
	Domain                  types.String `tfsdk:"domain"`
	IPv4Mode                types.String `tfsdk:"ipv4_mode"`
	IPv4Static              types.Object `tfsdk:"ipv4_static"`
	IPv6Mode                types.String `tfsdk:"ipv6_mode"`
	IPv6Static              types.Object `tfsdk:"ipv6_static"`
	LLDPMode                types.String `tfsdk:"lldp_mode"`
	LLDPTxTLVs              types.List   `tfsdk:"lldp_tx_tlvs"`
	MDNSMode                types.String `tfsdk:"mdns_mode"`
	TimeSyncMode            types.String `tfsdk:"time_sync_mode"`
	TimeSyncOrdering        types.List   `tfsdk:"time_sync_ordering"`
	TimeSyncDisableFallback types.Bool   `tfsdk:"time_sync_disable_fallback"`
	TimeSyncParallel        types.Int64  `tfsdk:"time_sync_parallel"`
	TimeSyncNTPServers      types.List   `tfsdk:"time_sync_ntp_servers"`
	TimeSyncHTTPURLs        types.List   `tfsdk:"time_sync_http_urls"`
}

type ipv4Model struct {
	Address types.String `tfsdk:"address"`
	Netmask types.String `tfsdk:"netmask"`
	Gateway types.String `tfsdk:"gateway"`
	DNS     types.List   `tfsdk:"dns"`
}

type ipv6Model struct {
	Prefix  types.String `tfsdk:"prefix"`
	Gateway types.String `tfsdk:"gateway"`
	DNS     types.List   `tfsdk:"dns"`
}

var (
	ipv4AttrTypes = map[string]attr.Type{
		"address": types.StringType,
		"netmask": types.StringType,
		"gateway": types.StringType,
		"dns":     types.ListType{ElemType: types.StringType},
	}
	ipv6AttrTypes = map[string]attr.Type{
		"prefix":  types.StringType,
		"gateway": types.StringType,
		"dns":     types.ListType{ElemType: types.StringType},
	}
)

// --- Terraform -> wire: only known, non-null values are set. ---

func strPtr(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

func listPtr(ctx context.Context, v types.List, diags *diag.Diagnostics) *[]string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	out := []string{}
	diags.Append(v.ElementsAs(ctx, &out, false)...)
	return &out
}

func listOrNil(ctx context.Context, v types.List, diags *diag.Diagnostics) []string {
	if p := listPtr(ctx, v, diags); p != nil {
		return *p
	}
	return nil
}

func (m networkSettingsModel) toWire(ctx context.Context) (networkWire, diag.Diagnostics) {
	var diags diag.Diagnostics
	w := networkWire{
		DHCPClient:         strPtr(m.DHCPClient),
		Hostname:           strPtr(m.Hostname),
		HTTPProxy:          strPtr(m.HTTPProxy),
		Domain:             strPtr(m.Domain),
		IPv4Mode:           strPtr(m.IPv4Mode),
		IPv6Mode:           strPtr(m.IPv6Mode),
		LLDPMode:           strPtr(m.LLDPMode),
		LLDPTxTLVs:         listPtr(ctx, m.LLDPTxTLVs, &diags),
		MDNSMode:           strPtr(m.MDNSMode),
		TimeSyncMode:       strPtr(m.TimeSyncMode),
		TimeSyncOrdering:   listPtr(ctx, m.TimeSyncOrdering, &diags),
		TimeSyncNTPServers: listPtr(ctx, m.TimeSyncNTPServers, &diags),
		TimeSyncHTTPURLs:   listPtr(ctx, m.TimeSyncHTTPURLs, &diags),
	}
	if !m.TimeSyncDisableFallback.IsNull() && !m.TimeSyncDisableFallback.IsUnknown() {
		b := m.TimeSyncDisableFallback.ValueBool()
		w.TimeSyncDisableFallback = &b
	}
	if !m.TimeSyncParallel.IsNull() && !m.TimeSyncParallel.IsUnknown() {
		n := m.TimeSyncParallel.ValueInt64()
		w.TimeSyncParallel = &n
	}
	if !m.IPv4Static.IsNull() && !m.IPv4Static.IsUnknown() {
		var v ipv4Model
		diags.Append(m.IPv4Static.As(ctx, &v, basetypes.ObjectAsOptions{})...)
		w.IPv4Static = &ipv4Wire{
			Address: v.Address.ValueString(),
			Netmask: v.Netmask.ValueString(),
			Gateway: v.Gateway.ValueString(),
			DNS:     listOrNil(ctx, v.DNS, &diags),
		}
	}
	if !m.IPv6Static.IsNull() && !m.IPv6Static.IsUnknown() {
		var v ipv6Model
		diags.Append(m.IPv6Static.As(ctx, &v, basetypes.ObjectAsOptions{})...)
		w.IPv6Static = &ipv6Wire{
			Prefix:  v.Prefix.ValueString(),
			Gateway: v.Gateway.ValueString(),
			DNS:     listOrNil(ctx, v.DNS, &diags),
		}
	}
	return w, diags
}

// mergeSettings writes the set fields of desired over current, keeping any
// field of current that this provider does not know about.
func mergeSettings(current map[string]json.RawMessage, desired networkWire) (map[string]json.RawMessage, error) {
	merged := make(map[string]json.RawMessage, len(current))
	for k, v := range current {
		merged[k] = v
	}
	b, err := json.Marshal(desired)
	if err != nil {
		return nil, err
	}
	var overlay map[string]json.RawMessage
	if err := json.Unmarshal(b, &overlay); err != nil {
		return nil, err
	}
	for k, v := range overlay {
		merged[k] = v
	}
	return merged, nil
}

// --- wire -> Terraform ---

func strVal(p *string) types.String {
	if p == nil {
		return types.StringNull()
	}
	return types.StringValue(*p)
}

// optStr maps "" to null, for nested attributes the device omits when empty.
func optStr(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

func listVal(ctx context.Context, p *[]string, diags *diag.Diagnostics) types.List {
	if p == nil {
		return types.ListNull(types.StringType)
	}
	v, d := types.ListValueFrom(ctx, types.StringType, *p)
	diags.Append(d...)
	return v
}

func optList(ctx context.Context, s []string, diags *diag.Diagnostics) types.List {
	if len(s) == 0 {
		return types.ListNull(types.StringType)
	}
	return listVal(ctx, &s, diags)
}

func fromWire(ctx context.Context, id string, w networkWire) (networkSettingsModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	m := networkSettingsModel{
		ID:                      types.StringValue(id),
		DHCPClient:              strVal(w.DHCPClient),
		Hostname:                strVal(w.Hostname),
		HTTPProxy:               strVal(w.HTTPProxy),
		Domain:                  strVal(w.Domain),
		IPv4Mode:                strVal(w.IPv4Mode),
		IPv6Mode:                strVal(w.IPv6Mode),
		LLDPMode:                strVal(w.LLDPMode),
		LLDPTxTLVs:              listVal(ctx, w.LLDPTxTLVs, &diags),
		MDNSMode:                strVal(w.MDNSMode),
		TimeSyncMode:            strVal(w.TimeSyncMode),
		TimeSyncOrdering:        listVal(ctx, w.TimeSyncOrdering, &diags),
		TimeSyncDisableFallback: types.BoolPointerValue(w.TimeSyncDisableFallback),
		TimeSyncParallel:        types.Int64PointerValue(w.TimeSyncParallel),
		TimeSyncNTPServers:      listVal(ctx, w.TimeSyncNTPServers, &diags),
		TimeSyncHTTPURLs:        listVal(ctx, w.TimeSyncHTTPURLs, &diags),
		IPv4Static:              types.ObjectNull(ipv4AttrTypes),
		IPv6Static:              types.ObjectNull(ipv6AttrTypes),
	}
	if w.IPv4Static != nil {
		v, d := types.ObjectValueFrom(ctx, ipv4AttrTypes, ipv4Model{
			Address: optStr(w.IPv4Static.Address),
			Netmask: optStr(w.IPv4Static.Netmask),
			Gateway: optStr(w.IPv4Static.Gateway),
			DNS:     optList(ctx, w.IPv4Static.DNS, &diags),
		})
		diags.Append(d...)
		m.IPv4Static = v
	}
	if w.IPv6Static != nil {
		v, d := types.ObjectValueFrom(ctx, ipv6AttrTypes, ipv6Model{
			Prefix:  optStr(w.IPv6Static.Prefix),
			Gateway: optStr(w.IPv6Static.Gateway),
			DNS:     optList(ctx, w.IPv6Static.DNS, &diags),
		})
		diags.Append(d...)
		m.IPv6Static = v
	}
	return m, diags
}

// --- reboot prediction, mirroring shouldRebootForNetworkChange in jetkvm/kvm network.go ---

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func sameIPv4(a, b *ipv4Wire) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Address == b.Address && a.Netmask == b.Netmask && a.Gateway == b.Gateway && slices.Equal(a.DNS, b.DNS)
}

// rebootReason returns why the device will reboot to apply desired, or "".
func rebootReason(current, desired networkWire) string {
	switch {
	case deref(desired.DHCPClient) != deref(current.DHCPClient):
		return "dhcp_client changes"
	case deref(desired.IPv4Mode) != deref(current.IPv4Mode):
		return "ipv4_mode changes"
	case deref(desired.IPv4Mode) == "static" && !sameIPv4(current.IPv4Static, desired.IPv4Static):
		return "ipv4_static changes while ipv4_mode is static"
	case deref(desired.IPv6Mode) != deref(current.IPv6Mode) && deref(current.DHCPClient) == "udhcpc":
		return "ipv6_mode changes while dhcp_client is udhcpc"
	}
	return ""
}

// newStaticAddress returns the IPv4 address the device moves to, or "".
func newStaticAddress(current, desired networkWire) string {
	if deref(desired.IPv4Mode) != "static" || desired.IPv4Static == nil {
		return ""
	}
	if deref(current.IPv4Mode) == "static" && current.IPv4Static != nil && current.IPv4Static.Address == desired.IPv4Static.Address {
		return ""
	}
	return desired.IPv4Static.Address
}
