package provider

import (
	"context"
	"strings"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type wireguardModel struct {
	ID         types.String `tfsdk:"id"`
	Enabled    types.Bool   `tfsdk:"enabled"`
	PrivateKey types.String `tfsdk:"private_key"`
	Addresses  types.List   `tfsdk:"addresses"`
	ListenPort types.Int64  `tfsdk:"listen_port"`
	MTU        types.Int64  `tfsdk:"mtu"`
	Peers      types.List   `tfsdk:"peers"`
}

type wgPeerModel struct {
	Name                types.String `tfsdk:"name"`
	PublicKey           types.String `tfsdk:"public_key"`
	PresharedKey        types.String `tfsdk:"preshared_key"`
	Endpoint            types.String `tfsdk:"endpoint"`
	AllowedIPs          types.List   `tfsdk:"allowed_ips"`
	PersistentKeepalive types.Int64  `tfsdk:"persistent_keepalive"`
}

var wgPeerAttrTypes = map[string]attr.Type{
	"name":                 types.StringType,
	"public_key":           types.StringType,
	"preshared_key":        types.StringType,
	"endpoint":             types.StringType,
	"allowed_ips":          types.ListType{ElemType: types.StringType},
	"persistent_keepalive": types.Int64Type,
}

// wgWire is wireguard.Config in github.com/jetkvm/kvm internal/wireguard.
type wgWire struct {
	Enabled    bool         `json:"enabled"`
	PrivateKey string       `json:"private_key,omitempty"`
	Addresses  []string     `json:"addresses"`
	ListenPort int64        `json:"listen_port,omitempty"`
	MTU        int64        `json:"mtu,omitempty"`
	Peers      []wgPeerWire `json:"peers"`
}

type wgPeerWire struct {
	Name                string   `json:"name,omitempty"`
	PublicKey           string   `json:"public_key"`
	PresharedKey        string   `json:"preshared_key,omitempty"`
	Endpoint            string   `json:"endpoint,omitempty"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive int64    `json:"persistent_keepalive"`
}

func optInt(n int64) types.Int64 {
	if n == 0 {
		return types.Int64Null()
	}
	return types.Int64Value(n)
}

// NewWireguardResource returns the jetkvm_wireguard resource.
func NewWireguardResource() resource.Resource {
	return &settingsResource[wireguardModel]{
		typeName: "wireguard",
		description: "Manages the WireGuard tunnel of the JetKVM (`getWireguardSettings` / `setWireguardSettings`).\n\n" +
			"The device never returns keys. `private_key` and `preshared_key` left out keep the stored keys, " +
			"and a key changed outside Terraform is not detected. The device normalizes keys, addresses and " +
			"allowed IPs, so write them in canonical form (such as `10.8.0.0/24`, not `10.8.0.1/24`).",
		attributes: map[string]schema.Attribute{
			"enabled": computedBool("Bring the tunnel up. Needs `private_key`, `addresses` and at least one peer."),
			"private_key": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Base64 private key of the JetKVM. Left out, the stored key is kept.",
			},
			"addresses":   optListAttr("Addresses of the JetKVM in the VPN, such as `10.8.0.5/24`."),
			"listen_port": computedInt("UDP listen port. `0` picks a random port."),
			"mtu":         computedInt("Tunnel MTU. `0` uses the default."),
			"peers": schema.ListNestedAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Peers, usually the VPN server.",
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name":       schema.StringAttribute{Optional: true, MarkdownDescription: "Label for the peer."},
						"public_key": schema.StringAttribute{Required: true, MarkdownDescription: "Base64 public key of the peer."},
						"preshared_key": schema.StringAttribute{
							Optional:            true,
							Sensitive:           true,
							MarkdownDescription: "Base64 preshared key. Left out, the stored key of the peer with the same `public_key` is kept.",
						},
						"endpoint": schema.StringAttribute{Optional: true, MarkdownDescription: "`host:port` of the peer."},
						"allowed_ips": schema.ListAttribute{
							Required:            true,
							ElementType:         types.StringType,
							MarkdownDescription: "Networks routed to the peer, such as `10.8.0.0/24`.",
						},
						"persistent_keepalive": schema.Int64Attribute{Optional: true, MarkdownDescription: "Keepalive interval in seconds."},
					},
				},
			},
		},
		read: func(ctx context.Context, c *client.Client, prior wireguardModel) (wireguardModel, error) {
			var (
				m   wireguardModel
				w   wgWire
				err error
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getWireguardSettings", nil, &w); err != nil {
				return m, err
			}
			m.Enabled = types.BoolValue(w.Enabled)
			m.PrivateKey = types.StringNull()
			if w.PrivateKey != "" {
				m.PrivateKey = prior.PrivateKey
			}
			if w.Addresses == nil {
				w.Addresses = []string{}
			}
			m.Addresses, _ = types.ListValueFrom(ctx, types.StringType, w.Addresses)
			m.ListenPort = types.Int64Value(w.ListenPort)
			m.MTU = types.Int64Value(w.MTU)

			priorPSK := map[string]types.String{}
			var priorPeers []wgPeerModel
			if set(prior.Peers) {
				_ = prior.Peers.ElementsAs(ctx, &priorPeers, false)
			}
			for _, p := range priorPeers {
				priorPSK[strings.TrimSpace(p.PublicKey.ValueString())] = p.PresharedKey
			}
			peers := make([]wgPeerModel, 0, len(w.Peers))
			for _, p := range w.Peers {
				pm := wgPeerModel{
					Name:                optStr(p.Name),
					PublicKey:           types.StringValue(p.PublicKey),
					PresharedKey:        types.StringNull(),
					Endpoint:            optStr(p.Endpoint),
					PersistentKeepalive: optInt(p.PersistentKeepalive),
				}
				if p.PresharedKey != "" {
					if psk, ok := priorPSK[p.PublicKey]; ok {
						pm.PresharedKey = psk
					}
				}
				if p.AllowedIPs == nil {
					p.AllowedIPs = []string{}
				}
				pm.AllowedIPs, _ = types.ListValueFrom(ctx, types.StringType, p.AllowedIPs)
				peers = append(peers, pm)
			}
			list, diags := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: wgPeerAttrTypes}, peers)
			if diags.HasError() {
				return m, diagError(diags)
			}
			m.Peers = list
			return m, nil
		},
		write: func(ctx context.Context, c *client.Client, plan, prior wireguardModel) error {
			if plan.Enabled.Equal(prior.Enabled) && plan.PrivateKey.Equal(prior.PrivateKey) &&
				(!set(plan.Addresses) || plan.Addresses.Equal(prior.Addresses)) &&
				(!set(plan.ListenPort) || plan.ListenPort.Equal(prior.ListenPort)) &&
				(!set(plan.MTU) || plan.MTU.Equal(prior.MTU)) &&
				(!set(plan.Peers) || plan.Peers.Equal(prior.Peers)) {
				return nil
			}
			// setWireguardSettings replaces the whole config. Start from the
			// current one, where keys are masked; the device keeps masked keys.
			var w wgWire
			if err := c.Call(ctx, "getWireguardSettings", nil, &w); err != nil {
				return err
			}
			currentPSK := map[string]string{}
			for _, p := range w.Peers {
				currentPSK[strings.TrimSpace(p.PublicKey)] = p.PresharedKey
			}
			if set(plan.Enabled) {
				w.Enabled = plan.Enabled.ValueBool()
			}
			if set(plan.PrivateKey) {
				w.PrivateKey = plan.PrivateKey.ValueString()
			}
			if set(plan.Addresses) {
				w.Addresses = []string{}
				if d := plan.Addresses.ElementsAs(ctx, &w.Addresses, false); d.HasError() {
					return diagError(d)
				}
			}
			if set(plan.ListenPort) {
				w.ListenPort = plan.ListenPort.ValueInt64()
			}
			if set(plan.MTU) {
				w.MTU = plan.MTU.ValueInt64()
			}
			if set(plan.Peers) {
				var peers []wgPeerModel
				if d := plan.Peers.ElementsAs(ctx, &peers, false); d.HasError() {
					return diagError(d)
				}
				w.Peers = make([]wgPeerWire, 0, len(peers))
				for _, p := range peers {
					pw := wgPeerWire{
						Name:                p.Name.ValueString(),
						PublicKey:           p.PublicKey.ValueString(),
						Endpoint:            p.Endpoint.ValueString(),
						AllowedIPs:          []string{},
						PersistentKeepalive: p.PersistentKeepalive.ValueInt64(),
					}
					if set(p.PresharedKey) {
						pw.PresharedKey = p.PresharedKey.ValueString()
					} else {
						pw.PresharedKey = currentPSK[strings.TrimSpace(pw.PublicKey)] // mask or ""
					}
					if d := p.AllowedIPs.ElementsAs(ctx, &pw.AllowedIPs, false); d.HasError() {
						return diagError(d)
					}
					w.Peers = append(w.Peers, pw)
				}
			}
			return call1(ctx, c, "setWireguardSettings", "settings", w)
		},
	}
}
