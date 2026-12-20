package provider

import (
	"context"
	"fmt"

	"github.com/dwhoban/terraform-provider-jetkvm/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// settingsResource is a resource for one group of device settings. There is
// one per device: Create and Update write the planned values, Read reads them
// back, and Delete only removes the resource from state.
//
// M is the Terraform model. read gets the prior model (plan or state) so that
// write-only values the device does not return, such as keys, can be kept.
type settingsResource[M any] struct {
	client      *client.Client
	typeName    string
	description string
	attributes  map[string]schema.Attribute
	read        func(ctx context.Context, c *client.Client, prior M) (M, error)
	write       func(ctx context.Context, c *client.Client, plan, prior M) error
}

var (
	_ resource.ResourceWithConfigure   = &settingsResource[struct{}]{}
	_ resource.ResourceWithImportState = &settingsResource[struct{}]{}
)

func (r *settingsResource[M]) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.typeName
}

func (r *settingsResource[M]) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attrs := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Computed:            true,
			MarkdownDescription: "Device ID of the JetKVM.",
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		},
	}
	for k, v := range r.attributes {
		attrs[k] = v
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: r.description + "\n\nThere is one per device. Destroying it only removes it from the Terraform state; the device keeps its settings.",
		Attributes:          attrs,
	}
}

func (r *settingsResource[M]) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *settingsResource[M]) apply(ctx context.Context, plan, prior M) (M, error) {
	if err := r.write(ctx, r.client, plan, prior); err != nil {
		return plan, err
	}
	return r.read(ctx, r.client, plan)
}

func (r *settingsResource[M]) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, prior M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// The settings exist before Terraform manages them: read them as the prior
	// values, so write only changes what the plan sets.
	prior, err := r.read(ctx, r.client, prior)
	if err == nil {
		prior, err = r.apply(ctx, plan, prior)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to apply jetkvm_"+r.typeName, err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, prior)...)
}

func (r *settingsResource[M]) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state M
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	got, err := r.apply(ctx, plan, state)
	if err != nil {
		resp.Diagnostics.AddError("Unable to apply jetkvm_"+r.typeName, err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *settingsResource[M]) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state M
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	got, err := r.read(ctx, r.client, state)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read jetkvm_"+r.typeName, err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, got)...)
}

func (r *settingsResource[M]) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddWarning("Settings left on the JetKVM",
		"jetkvm_"+r.typeName+" was removed from the Terraform state. The settings on the device did not change.")
}

// ImportState accepts any ID, such as the device ID; Read replaces it.
func (r *settingsResource[M]) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// --- helpers shared by the settings resources ---

func deviceID(ctx context.Context, c *client.Client) (types.String, error) {
	var id string
	err := c.Call(ctx, "getDeviceID", nil, &id)
	return types.StringValue(id), err
}

// set reports whether a planned value is known and not null, so it is written.
func set(v interface {
	IsNull() bool
	IsUnknown() bool
}) bool {
	return !v.IsNull() && !v.IsUnknown()
}

// diagError turns framework diagnostics into an error.
func diagError(d diag.Diagnostics) error {
	for _, e := range d.Errors() {
		return fmt.Errorf("%s: %s", e.Summary(), e.Detail())
	}
	return nil
}

// call1 calls a setter that takes one named parameter.
func call1(ctx context.Context, c *client.Client, method, param string, value any) error {
	return c.Call(ctx, method, map[string]any{param: value}, nil)
}

func computedBool(desc string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Optional:            true,
		Computed:            true,
		MarkdownDescription: desc,
		PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
	}
}

func computedInt(desc string) schema.Int64Attribute {
	return schema.Int64Attribute{
		Optional:            true,
		Computed:            true,
		MarkdownDescription: desc,
		PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
	}
}

// readOnly is for status values the device reports. They are not planned.
func readOnlyBool(desc string) schema.BoolAttribute {
	return schema.BoolAttribute{Computed: true, MarkdownDescription: desc}
}

func readOnlyString(desc string) schema.StringAttribute {
	return schema.StringAttribute{Computed: true, MarkdownDescription: desc}
}
