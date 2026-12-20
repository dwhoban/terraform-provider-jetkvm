package provider

import (
	"context"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// --- jetkvm_updates ---

type updatesModel struct {
	ID         types.String `tfsdk:"id"`
	AutoUpdate types.Bool   `tfsdk:"auto_update"`
	DevChannel types.Bool   `tfsdk:"dev_channel"`
}

// NewUpdatesResource returns the jetkvm_updates resource.
func NewUpdatesResource() resource.Resource {
	return &settingsResource[updatesModel]{
		typeName:    "updates",
		description: "Manages firmware updates of the JetKVM: automatic updates and the development channel.",
		attributes: map[string]schema.Attribute{
			"auto_update": computedBool("Install updates automatically (`setAutoUpdateState`)."),
			"dev_channel": computedBool("Include pre-release (development) versions in updates (`setDevChannelState`)."),
		},
		read: func(ctx context.Context, c *client.Client, _ updatesModel) (updatesModel, error) {
			var (
				m        updatesModel
				err      error
				auto, dv bool
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getAutoUpdateState", nil, &auto); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getDevChannelState", nil, &dv); err != nil {
				return m, err
			}
			m.AutoUpdate, m.DevChannel = types.BoolValue(auto), types.BoolValue(dv)
			return m, nil
		},
		write: func(ctx context.Context, c *client.Client, plan, prior updatesModel) error {
			if set(plan.AutoUpdate) && !plan.AutoUpdate.Equal(prior.AutoUpdate) {
				if err := call1(ctx, c, "setAutoUpdateState", "enabled", plan.AutoUpdate.ValueBool()); err != nil {
					return err
				}
			}
			if set(plan.DevChannel) && !plan.DevChannel.Equal(prior.DevChannel) {
				return call1(ctx, c, "setDevChannelState", "enabled", plan.DevChannel.ValueBool())
			}
			return nil
		},
	}
}

// --- jetkvm_log_level ---

type logLevelModel struct {
	ID    types.String `tfsdk:"id"`
	Level types.String `tfsdk:"level"`
}

// NewLogLevelResource returns the jetkvm_log_level resource.
func NewLogLevelResource() resource.Resource {
	return &settingsResource[logLevelModel]{
		typeName:    "log_level",
		description: "Manages the default log level of the JetKVM (`setDefaultLogLevel`).",
		attributes: map[string]schema.Attribute{
			"level": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "`TRACE`, `DEBUG`, `INFO`, `WARN` or `ERROR`.",
				Validators:          []validator.String{stringvalidator.OneOf("TRACE", "DEBUG", "INFO", "WARN", "ERROR")},
			},
		},
		read: func(ctx context.Context, c *client.Client, _ logLevelModel) (logLevelModel, error) {
			var (
				m     logLevelModel
				err   error
				level string
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			err = c.Call(ctx, "getDefaultLogLevel", nil, &level)
			m.Level = types.StringValue(level)
			return m, err
		},
		write: func(ctx context.Context, c *client.Client, plan, prior logLevelModel) error {
			if plan.Level.Equal(prior.Level) {
				return nil
			}
			return call1(ctx, c, "setDefaultLogLevel", "level", plan.Level.ValueString())
		},
	}
}

// --- jetkvm_cloud ---

type cloudModel struct {
	ID        types.String `tfsdk:"id"`
	APIURL    types.String `tfsdk:"api_url"`
	AppURL    types.String `tfsdk:"app_url"`
	Connected types.Bool   `tfsdk:"connected"`
	Online    types.Bool   `tfsdk:"online"`
}

type cloudWire struct {
	Online    bool   `json:"online"`
	Connected bool   `json:"connected"`
	URL       string `json:"url"`
	AppURL    string `json:"appUrl"`
}

// NewCloudResource returns the jetkvm_cloud resource.
func NewCloudResource() resource.Resource {
	return &settingsResource[cloudModel]{
		typeName: "cloud",
		description: "Manages the JetKVM Cloud URLs (`setCloudUrl`). Adopting the device into a cloud account " +
			"works only in the web UI.",
		attributes: map[string]schema.Attribute{
			"api_url":   optStringAttr("Cloud API URL, such as `https://api.jetkvm.com`."),
			"app_url":   optStringAttr("Cloud app URL, such as `https://app.jetkvm.com`."),
			"connected": readOnlyBool("The device is adopted into a cloud account."),
			"online":    readOnlyBool("The device is connected to the cloud now."),
		},
		read: func(ctx context.Context, c *client.Client, _ cloudModel) (cloudModel, error) {
			var (
				m   cloudModel
				w   cloudWire
				err error
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			err = c.Call(ctx, "getCloudState", nil, &w)
			m.APIURL, m.AppURL = types.StringValue(w.URL), types.StringValue(w.AppURL)
			m.Connected, m.Online = types.BoolValue(w.Connected), types.BoolValue(w.Online)
			return m, err
		},
		write: func(ctx context.Context, c *client.Client, plan, prior cloudModel) error {
			api, app := prior.APIURL, prior.AppURL
			if set(plan.APIURL) {
				api = plan.APIURL
			}
			if set(plan.AppURL) {
				app = plan.AppURL
			}
			if api.Equal(prior.APIURL) && app.Equal(prior.AppURL) {
				return nil
			}
			return c.Call(ctx, "setCloudUrl", map[string]any{"apiUrl": api.ValueString(), "appUrl": app.ValueString()}, nil)
		},
	}
}
