package provider

import (
	"bytes"
	"context"
	"encoding/pem"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type tlsModel struct {
	ID          types.String `tfsdk:"id"`
	Mode        types.String `tfsdk:"mode"`
	Certificate types.String `tfsdk:"certificate"`
	PrivateKey  types.String `tfsdk:"private_key"`
}

type tlsWire struct {
	Mode        string `json:"mode"`
	Certificate string `json:"certificate"`
	PrivateKey  string `json:"privateKey"`
}

// samePEM reports whether two PEM texts hold the same blocks, ignoring
// whitespace and headers. The device returns the certificate re-encoded.
func samePEM(a, b string) bool {
	var ab, bb [][]byte
	for rest := []byte(a); ; {
		var blk *pem.Block
		if blk, rest = pem.Decode(rest); blk == nil {
			break
		}
		ab = append(ab, blk.Bytes)
	}
	for rest := []byte(b); ; {
		var blk *pem.Block
		if blk, rest = pem.Decode(rest); blk == nil {
			break
		}
		bb = append(bb, blk.Bytes)
	}
	if len(ab) == 0 || len(ab) != len(bb) {
		return false
	}
	for i := range ab {
		if !bytes.Equal(ab[i], bb[i]) {
			return false
		}
	}
	return true
}

// NewTLSResource returns the jetkvm_tls resource.
func NewTLSResource() resource.Resource {
	return &settingsResource[tlsModel]{
		typeName: "tls",
		description: "Manages HTTPS for the JetKVM web UI and API (`getTLSState` / `setTLSState`).\n\n" +
			"-> With HTTPS on, use an `https://` provider `host`. The `tailscale` mode redirects HTTP to HTTPS.",
		attributes: map[string]schema.Attribute{
			"mode": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`disabled`, `self-signed`, `custom` or `tailscale`.",
				Validators:          []validator.String{stringvalidator.OneOf("disabled", "self-signed", "custom", "tailscale")},
			},
			"certificate": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "PEM certificate chain. Required when `mode` is `custom`.",
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRoot("private_key")),
				},
			},
			"private_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "PEM private key for `certificate`. The device never returns it, so a change made " +
					"outside Terraform is not detected.",
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRoot("certificate")),
				},
			},
		},
		read: func(ctx context.Context, c *client.Client, prior tlsModel) (tlsModel, error) {
			var (
				m   tlsModel
				w   tlsWire
				err error
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getTLSState", nil, &w); err != nil {
				return m, err
			}
			m.Mode = types.StringValue(w.Mode)
			m.Certificate = types.StringNull()
			m.PrivateKey = types.StringNull()
			if w.Mode == "custom" {
				m.Certificate = types.StringValue(w.Certificate)
				if samePEM(prior.Certificate.ValueString(), w.Certificate) {
					m.Certificate = prior.Certificate
					m.PrivateKey = prior.PrivateKey
				}
			}
			return m, nil
		},
		write: func(ctx context.Context, c *client.Client, plan, prior tlsModel) error {
			if plan.Mode.Equal(prior.Mode) && plan.Certificate.Equal(prior.Certificate) && plan.PrivateKey.Equal(prior.PrivateKey) {
				return nil
			}
			return call1(ctx, c, "setTLSState", "state", tlsWire{
				Mode:        plan.Mode.ValueString(),
				Certificate: plan.Certificate.ValueString(),
				PrivateKey:  plan.PrivateKey.ValueString(),
			})
		},
	}
}
