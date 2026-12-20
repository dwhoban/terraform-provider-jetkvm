package provider

import (
	"context"
	"fmt"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Remote access networks: Tailscale and NetBird. Both refuse to turn off the
// last way in when local network access is off.

// --- jetkvm_tailscale ---

type tailscaleModel struct {
	ID           types.String `tfsdk:"id"`
	Enabled      types.Bool   `tfsdk:"enabled"`
	ControlURL   types.String `tfsdk:"control_url"`
	ExitNode     types.Bool   `tfsdk:"exit_node"`
	AuthKey      types.String `tfsdk:"auth_key"`
	Running      types.Bool   `tfsdk:"running"`
	BackendState types.String `tfsdk:"backend_state"`
	Tailnet      types.String `tfsdk:"tailnet"`
}

type tailscaleWire struct {
	Enabled      bool   `json:"enabled"`
	Running      bool   `json:"running"`
	BackendState string `json:"backendState"`
	ControlURL   string `json:"controlURL"`
	Tailnet      string `json:"tailnet"`
	ExitNode     *struct {
		Enabled bool `json:"enabled"`
	} `json:"exitNode"`
	Error string `json:"error"`
}

// NewTailscaleResource returns the jetkvm_tailscale resource.
func NewTailscaleResource() resource.Resource {
	return &settingsResource[tailscaleModel]{
		typeName: "tailscale",
		description: "Manages the Tailscale client on the JetKVM.\n\n" +
			"-> Changing `control_url` or turning Tailscale on or off can change how this provider reaches the device.",
		attributes: map[string]schema.Attribute{
			"enabled":     computedBool("Run Tailscale (`setTailscaleEnabled`)."),
			"control_url": optStringAttr("Control server URL, such as `https://controlplane.tailscale.com` or a Headscale URL."),
			"exit_node":   computedBool("Offer the JetKVM as an exit node. Needs Tailscale running. Approve it in the Tailscale admin console."),
			"auth_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "Auth key to log in with (`loginTailscale`). Used when it is set or changed. " +
					"The device does not return it. Needs `enabled = true`.",
			},
			"running":       readOnlyBool("Tailscale is running."),
			"backend_state": readOnlyString("Tailscale backend state, such as `Running` or `NeedsLogin`."),
			"tailnet":       readOnlyString("Name of the tailnet."),
		},
		read: func(ctx context.Context, c *client.Client, prior tailscaleModel) (tailscaleModel, error) {
			var (
				m   tailscaleModel
				w   tailscaleWire
				err error
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getTailscaleStatus", nil, &w); err != nil {
				return m, err
			}
			m.Enabled = types.BoolValue(w.Enabled)
			m.ControlURL = types.StringValue(w.ControlURL)
			m.ExitNode = types.BoolValue(w.ExitNode != nil && w.ExitNode.Enabled)
			m.AuthKey = prior.AuthKey
			m.Running = types.BoolValue(w.Running)
			m.BackendState = types.StringValue(w.BackendState)
			m.Tailnet = types.StringValue(w.Tailnet)
			return m, nil
		},
		write: func(ctx context.Context, c *client.Client, plan, prior tailscaleModel) error {
			if set(plan.ControlURL) && !plan.ControlURL.Equal(prior.ControlURL) {
				if err := call1(ctx, c, "setTailscaleControlURL", "controlURL", plan.ControlURL.ValueString()); err != nil {
					return err
				}
			}
			if set(plan.Enabled) && !plan.Enabled.Equal(prior.Enabled) {
				if err := call1(ctx, c, "setTailscaleEnabled", "enabled", plan.Enabled.ValueBool()); err != nil {
					return err
				}
			}
			if set(plan.AuthKey) && !plan.AuthKey.Equal(prior.AuthKey) {
				if err := call1(ctx, c, "loginTailscale", "authKey", plan.AuthKey.ValueString()); err != nil {
					return fmt.Errorf("logging in to Tailscale: %w", err)
				}
			}
			if set(plan.ExitNode) && !plan.ExitNode.Equal(prior.ExitNode) {
				return call1(ctx, c, "setTailscaleExitNode", "enabled", plan.ExitNode.ValueBool())
			}
			return nil
		},
	}
}

// --- jetkvm_netbird ---

type netbirdModel struct {
	ID            types.String `tfsdk:"id"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	ManagementURL types.String `tfsdk:"management_url"`
	SetupKey      types.String `tfsdk:"setup_key"`
	State         types.String `tfsdk:"state"`
	DNSName       types.String `tfsdk:"dns_name"`
	IPv4          types.String `tfsdk:"ipv4"`
}

type netbirdWire struct {
	Enabled       bool   `json:"enabled"`
	State         string `json:"state"`
	ManagementURL string `json:"managementURL"`
	DNSName       string `json:"dnsName"`
	IPv4          string `json:"ipv4"`
}

// NewNetbirdResource returns the jetkvm_netbird resource.
func NewNetbirdResource() resource.Resource {
	return &settingsResource[netbirdModel]{
		typeName:    "netbird",
		description: "Manages the NetBird client on the JetKVM.",
		attributes: map[string]schema.Attribute{
			"enabled":        computedBool("Run NetBird (`setNetbirdEnabled`)."),
			"management_url": optStringAttr("Management server URL, such as `https://api.netbird.io`."),
			"setup_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "Setup key to log in with (`loginNetbird`). Used when it is set or changed. " +
					"The device does not return it.",
			},
			"state":    readOnlyString("Connection state, such as `stopped` or `connected`."),
			"dns_name": readOnlyString("DNS name of the JetKVM in NetBird."),
			"ipv4":     readOnlyString("NetBird IPv4 address of the JetKVM."),
		},
		read: func(ctx context.Context, c *client.Client, prior netbirdModel) (netbirdModel, error) {
			var (
				m   netbirdModel
				w   netbirdWire
				err error
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getNetbirdStatus", nil, &w); err != nil {
				return m, err
			}
			m.Enabled = types.BoolValue(w.Enabled)
			m.ManagementURL = types.StringValue(w.ManagementURL)
			m.SetupKey = prior.SetupKey
			m.State = types.StringValue(w.State)
			m.DNSName = types.StringValue(w.DNSName)
			m.IPv4 = types.StringValue(w.IPv4)
			return m, nil
		},
		write: func(ctx context.Context, c *client.Client, plan, prior netbirdModel) error {
			if set(plan.ManagementURL) && !plan.ManagementURL.Equal(prior.ManagementURL) {
				if err := call1(ctx, c, "setNetbirdManagementURL", "managementURL", plan.ManagementURL.ValueString()); err != nil {
					return err
				}
			}
			if set(plan.Enabled) && !plan.Enabled.Equal(prior.Enabled) {
				if err := call1(ctx, c, "setNetbirdEnabled", "enabled", plan.Enabled.ValueBool()); err != nil {
					return err
				}
			}
			if set(plan.SetupKey) && !plan.SetupKey.Equal(prior.SetupKey) {
				if err := call1(ctx, c, "loginNetbird", "setupKey", plan.SetupKey.ValueString()); err != nil {
					return fmt.Errorf("logging in to NetBird: %w", err)
				}
			}
			return nil
		},
	}
}
