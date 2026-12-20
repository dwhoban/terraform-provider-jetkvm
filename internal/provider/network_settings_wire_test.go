package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

// Shape of a real getNetworkSettings response (firmware 0.5.13).
const sampleSettings = `{"dhcp_client":"jetdhcpc","hostname":"kvm01","http_proxy":null,"domain":"example.lan",
"ipv4_mode":"dhcp","ipv4_static":{"address":"10.0.0.5","netmask":"255.255.255.0","gateway":"10.0.0.1","dns":["10.0.0.1"]},
"ipv6_mode":"slaac","ipv6_static":{"prefix":"2001:db8::5/64","gateway":""},
"lldp_mode":"basic","lldp_tx_tlvs":["chassis","port","system","vlan"],"mdns_mode":"auto",
"time_sync_mode":"ntp_and_http","time_sync_ordering":["ntp","http"],"time_sync_disable_fallback":false,"time_sync_parallel":4,
"future_field":"keep me"}`

func sample(t *testing.T) (map[string]json.RawMessage, networkWire) {
	t.Helper()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(sampleSettings), &raw); err != nil {
		t.Fatal(err)
	}
	w, err := decodeWire(raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw, w
}

func TestRoundTripKeepsValues(t *testing.T) {
	ctx := context.Background()
	raw, w := sample(t)
	m, diags := fromWire(ctx, "dev1", w)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if !m.HTTPProxy.IsNull() {
		t.Errorf("http_proxy = %v, want null", m.HTTPProxy)
	}
	if m.TimeSyncParallel.ValueInt64() != 4 || m.TimeSyncDisableFallback.ValueBool() {
		t.Errorf("time sync = %v %v", m.TimeSyncParallel, m.TimeSyncDisableFallback)
	}
	var v6 ipv6Model
	m.IPv6Static.As(ctx, &v6, basetypes.ObjectAsOptions{})
	if !v6.Gateway.IsNull() || !v6.DNS.IsNull() {
		t.Errorf("empty nested values should be null: %+v", v6)
	}

	// Sending the read state back changes nothing and keeps unknown fields.
	back, diags := m.toWire(ctx)
	if diags.HasError() {
		t.Fatal(diags)
	}
	merged, err := mergeSettings(raw, back)
	if err != nil {
		t.Fatal(err)
	}
	if string(merged["future_field"]) != `"keep me"` {
		t.Errorf("future_field lost: %s", merged["future_field"])
	}
	got, _ := decodeWire(merged)
	if reason := rebootReason(w, got); reason != "" {
		t.Errorf("no-op apply predicts reboot: %s", reason)
	}
}

func TestMergeOnlyOverwritesSetFields(t *testing.T) {
	raw, _ := sample(t)
	m := networkSettingsModel{
		Hostname:                types.StringValue("kvm02"),
		TimeSyncDisableFallback: types.BoolValue(true),
		LLDPTxTLVs:              types.ListValueMust(types.StringType, nil), // explicit empty list
		Domain:                  types.StringUnknown(),
		IPv4Static:              types.ObjectNull(ipv4AttrTypes),
		IPv6Static:              types.ObjectNull(ipv6AttrTypes),
		TimeSyncOrdering:        types.ListNull(types.StringType),
		TimeSyncNTPServers:      types.ListNull(types.StringType),
		TimeSyncHTTPURLs:        types.ListNull(types.StringType),
	}
	overlay, diags := m.toWire(context.Background())
	if diags.HasError() {
		t.Fatal(diags)
	}
	merged, _ := mergeSettings(raw, overlay)
	w, _ := decodeWire(merged)
	if *w.Hostname != "kvm02" || *w.Domain != "example.lan" || !*w.TimeSyncDisableFallback {
		t.Errorf("merge = hostname %q domain %q fallback %v", *w.Hostname, *w.Domain, *w.TimeSyncDisableFallback)
	}
	if string(merged["lldp_tx_tlvs"]) != "[]" {
		t.Errorf("explicit empty list not sent: %s", merged["lldp_tx_tlvs"])
	}
	if w.IPv4Static.Address != "10.0.0.5" {
		t.Errorf("ipv4_static lost: %+v", w.IPv4Static)
	}
}

func TestRebootReason(t *testing.T) {
	_, cur := sample(t)
	s := func(v string) *string { return &v }

	cases := map[string]struct {
		edit   func(w *networkWire)
		reboot bool
		addr   string
	}{
		"hostname only":       {func(w *networkWire) { w.Hostname = s("x") }, false, ""},
		"dhcp client":         {func(w *networkWire) { w.DHCPClient = s("udhcpc") }, true, ""},
		"to static":           {func(w *networkWire) { w.IPv4Mode = s("static") }, true, "10.0.0.5"},
		"static addr in dhcp": {func(w *networkWire) { w.IPv4Static = &ipv4Wire{Address: "10.0.0.9"} }, false, ""},
		"ipv6 mode, jetdhcpc": {func(w *networkWire) { w.IPv6Mode = s("disabled") }, false, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			want := cur
			tc.edit(&want)
			if got := rebootReason(cur, want) != ""; got != tc.reboot {
				t.Errorf("reboot = %v, want %v", got, tc.reboot)
			}
			if got := newStaticAddress(cur, want); got != tc.addr {
				t.Errorf("new address = %q, want %q", got, tc.addr)
			}
		})
	}

	// In static mode, changing the static address reboots and moves the device.
	static := cur
	static.IPv4Mode = s("static")
	moved := static
	moved.IPv4Static = &ipv4Wire{Address: "10.0.0.9", Netmask: "255.255.255.0"}
	if rebootReason(static, moved) == "" || newStaticAddress(static, moved) != "10.0.0.9" {
		t.Error("static address change should reboot and move")
	}

	// With udhcpc, an IPv6 mode change reboots.
	ud := cur
	ud.DHCPClient = s("udhcpc")
	ud6 := ud
	ud6.IPv6Mode = s("disabled")
	if rebootReason(ud, ud6) == "" {
		t.Error("ipv6 mode change with udhcpc should reboot")
	}
}
