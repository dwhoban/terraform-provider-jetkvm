package provider

import (
	"context"
	"regexp"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var hostnameRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

type accessModel struct {
	ID                    types.String `tfsdk:"id"`
	ExtraHostnames        types.List   `tfsdk:"extra_hostnames"`
	LocalLoopbackOnly     types.Bool   `tfsdk:"local_loopback_only"`
	SessionTimeoutMinutes types.Int64  `tfsdk:"session_timeout_minutes"`
}

// NewAccessResource returns the jetkvm_access resource.
func NewAccessResource() resource.Resource {
	hostnames := optListAttr("Other names the JetKVM answers to while it has no password (`getExtraHostnames`). At most 8. " +
		"Use lower case: the device stores names in lower case.")
	hostnames.Validators = []validator.List{
		listvalidator.SizeAtMost(8),
		listvalidator.ValueStringsAre(stringvalidator.RegexMatches(hostnameRE, "must be a lower-case host name, not an IP address")),
	}

	timeout := computedInt("Minutes of inactivity before a web UI session ends. `0` turns the timeout off. At most 1440.")
	timeout.Validators = []validator.Int64{int64validator.Between(0, 1440)}

	return &settingsResource[accessModel]{
		typeName:    "access",
		description: "Manages how the JetKVM can be reached: other host names, loopback-only mode and the web UI session timeout.",
		attributes: map[string]schema.Attribute{
			"extra_hostnames": hostnames,
			"local_loopback_only": computedBool("Accept web and API connections only from the JetKVM itself (`localhost`). " +
				"**Setting this to `true` cuts off this provider** unless it reaches the device through a tunnel on the device."),
			"session_timeout_minutes": timeout,
		},
		read: func(ctx context.Context, c *client.Client, _ accessModel) (accessModel, error) {
			var (
				m         accessModel
				err       error
				names     []string
				loopback  bool
				timeoutMn int64
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getExtraHostnames", nil, &names); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getLocalLoopbackOnly", nil, &loopback); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getLocalAuthSessionTimeout", nil, &timeoutMn); err != nil {
				return m, err
			}
			if names == nil {
				names = []string{}
			}
			m.ExtraHostnames, _ = types.ListValueFrom(ctx, types.StringType, names)
			m.LocalLoopbackOnly = types.BoolValue(loopback)
			m.SessionTimeoutMinutes = types.Int64Value(timeoutMn)
			return m, nil
		},
		write: func(ctx context.Context, c *client.Client, plan, prior accessModel) error {
			if set(plan.ExtraHostnames) && !plan.ExtraHostnames.Equal(prior.ExtraHostnames) {
				names := []string{}
				if d := plan.ExtraHostnames.ElementsAs(ctx, &names, false); d.HasError() {
					return diagError(d)
				}
				if err := call1(ctx, c, "setExtraHostnames", "hostnames", names); err != nil {
					return err
				}
			}
			if set(plan.SessionTimeoutMinutes) && !plan.SessionTimeoutMinutes.Equal(prior.SessionTimeoutMinutes) {
				if err := call1(ctx, c, "setLocalAuthSessionTimeout", "timeoutMinutes", plan.SessionTimeoutMinutes.ValueInt64()); err != nil {
					return err
				}
			}
			// Last, because turning it on can cut off this provider.
			if set(plan.LocalLoopbackOnly) && !plan.LocalLoopbackOnly.Equal(prior.LocalLoopbackOnly) {
				if err := call1(ctx, c, "setLocalLoopbackOnly", "enabled", plan.LocalLoopbackOnly.ValueBool()); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
