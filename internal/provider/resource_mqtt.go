package provider

import (
	"context"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// secretMask is what the device returns in place of a stored secret
// (MQTT password, WireGuard keys). Sending it back keeps the stored value.
const secretMask = "********"

type mqttModel struct {
	ID                   types.String `tfsdk:"id"`
	Enabled              types.Bool   `tfsdk:"enabled"`
	Broker               types.String `tfsdk:"broker"`
	Port                 types.Int64  `tfsdk:"port"`
	Username             types.String `tfsdk:"username"`
	Password             types.String `tfsdk:"password"`
	BaseTopic            types.String `tfsdk:"base_topic"`
	UseTLS               types.Bool   `tfsdk:"use_tls"`
	TLSInsecure          types.Bool   `tfsdk:"tls_insecure"`
	EnableHADiscovery    types.Bool   `tfsdk:"enable_ha_discovery"`
	EnableActions        types.Bool   `tfsdk:"enable_actions"`
	EnableKeyboardMacros types.Bool   `tfsdk:"enable_keyboard_macros"`
	DebounceMs           types.Int64  `tfsdk:"debounce_ms"`
}

// mqttWire is MQTTConfig in github.com/jetkvm/kvm mqtt.go.
type mqttWire struct {
	Enabled              bool   `json:"enabled"`
	Broker               string `json:"broker"`
	Port                 int64  `json:"port"`
	Username             string `json:"username"`
	Password             string `json:"password"`
	BaseTopic            string `json:"base_topic"`
	UseTLS               bool   `json:"use_tls"`
	TLSInsecure          bool   `json:"tls_insecure"`
	EnableHADiscovery    bool   `json:"enable_ha_discovery"`
	EnableActions        bool   `json:"enable_actions"`
	EnableKeyboardMacros bool   `json:"enable_keyboard_macros"`
	DebounceMs           int64  `json:"debounce_ms"`
}

// NewMQTTResource returns the jetkvm_mqtt resource.
func NewMQTTResource() resource.Resource {
	port := computedInt("Broker port, 1 to 65535.")
	port.Validators = []validator.Int64{int64validator.Between(1, 65535)}
	debounce := computedInt("Minimum milliseconds between state updates.")
	debounce.Validators = []validator.Int64{int64validator.AtLeast(0)}

	return &settingsResource[mqttModel]{
		typeName:    "mqtt",
		description: "Manages the MQTT client of the JetKVM, including Home Assistant discovery (`getMqttSettings` / `setMqttSettings`).",
		attributes: map[string]schema.Attribute{
			"enabled":  computedBool("Connect to the MQTT broker. Needs `broker`."),
			"broker":   optStringAttr("Broker host name or address."),
			"port":     port,
			"username": optStringAttr("Broker user name."),
			"password": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "Broker password. The device does not return it, so a change made outside Terraform is not detected. " +
					"Left out, the stored password is kept.",
			},
			"base_topic":             optStringAttr("Topic prefix. The device uses `jetkvm` when empty."),
			"use_tls":                computedBool("Connect with TLS."),
			"tls_insecure":           computedBool("Skip verification of the broker certificate."),
			"enable_ha_discovery":    computedBool("Publish Home Assistant discovery messages."),
			"enable_actions":         computedBool("Accept commands (power, keyboard and so on) over MQTT."),
			"enable_keyboard_macros": computedBool("Accept keyboard macros over MQTT."),
			"debounce_ms":            debounce,
		},
		read: func(ctx context.Context, c *client.Client, prior mqttModel) (mqttModel, error) {
			var (
				m   mqttModel
				w   mqttWire
				err error
			)
			if m.ID, err = deviceID(ctx, c); err != nil {
				return m, err
			}
			if err = c.Call(ctx, "getMqttSettings", nil, &w); err != nil {
				return m, err
			}
			m.Enabled = types.BoolValue(w.Enabled)
			m.Broker = types.StringValue(w.Broker)
			m.Port = types.Int64Value(w.Port)
			m.Username = types.StringValue(w.Username)
			m.Password = types.StringNull()
			if w.Password != "" {
				m.Password = prior.Password // the device returns only the mask
			}
			m.BaseTopic = types.StringValue(w.BaseTopic)
			m.UseTLS = types.BoolValue(w.UseTLS)
			m.TLSInsecure = types.BoolValue(w.TLSInsecure)
			m.EnableHADiscovery = types.BoolValue(w.EnableHADiscovery)
			m.EnableActions = types.BoolValue(w.EnableActions)
			m.EnableKeyboardMacros = types.BoolValue(w.EnableKeyboardMacros)
			m.DebounceMs = types.Int64Value(w.DebounceMs)
			return m, nil
		},
		write: func(ctx context.Context, c *client.Client, plan, _ mqttModel) error {
			// setMqttSettings replaces the whole config: start from the
			// current one (password masked, which the device keeps).
			var w mqttWire
			if err := c.Call(ctx, "getMqttSettings", nil, &w); err != nil {
				return err
			}
			before := w
			setB := func(dst *bool, v types.Bool) {
				if set(v) {
					*dst = v.ValueBool()
				}
			}
			setS := func(dst *string, v types.String) {
				if set(v) {
					*dst = v.ValueString()
				}
			}
			setI := func(dst *int64, v types.Int64) {
				if set(v) {
					*dst = v.ValueInt64()
				}
			}
			setB(&w.Enabled, plan.Enabled)
			setS(&w.Broker, plan.Broker)
			setI(&w.Port, plan.Port)
			setS(&w.Username, plan.Username)
			setS(&w.Password, plan.Password)
			setS(&w.BaseTopic, plan.BaseTopic)
			setB(&w.UseTLS, plan.UseTLS)
			setB(&w.TLSInsecure, plan.TLSInsecure)
			setB(&w.EnableHADiscovery, plan.EnableHADiscovery)
			setB(&w.EnableActions, plan.EnableActions)
			setB(&w.EnableKeyboardMacros, plan.EnableKeyboardMacros)
			setI(&w.DebounceMs, plan.DebounceMs)
			if w == before {
				return nil
			}
			return call1(ctx, c, "setMqttSettings", "settings", w)
		},
	}
}
