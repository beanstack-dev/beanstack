package resources

import (
	"beanstack/api/controlplane/northbound"
	"context"
	"fmt"
	beanstack "provider/internal/client"
	"provider/validators"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &VipAttachmentResource{}
	_ resource.ResourceWithConfigure   = &VipAttachmentResource{}
	_ resource.ResourceWithImportState = &VipAttachmentResource{}
)

func NewVipAttachmentResource() resource.Resource {
	return &VipAttachmentResource{}
}

type VipAttachmentResource struct {
	client *beanstack.Client
}

type VipAttachmentResourceModel struct {
	ID               types.String `tfsdk:"id"`
	VipID            types.String `tfsdk:"vip_id"`
	InstanceID       types.String `tfsdk:"instance_id"`
	Take             types.Bool   `tfsdk:"take"`
	HolderInstanceID types.String `tfsdk:"holder_instance_id"`
}

func (r *VipAttachmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vip_attachment"
}

func (r *VipAttachmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Puts a vip on an instance. This records the initial placement, it does not enforce it: instances claim vips themselves when they fail over, and a claim is never read as drift, so Terraform never moves a vip back. holder_instance_id shows where the vip is now. Destroying the attachment detaches the vip only if this instance still holds it. The instance must be placed and on the vip's network; containers cannot hold vips.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the attachment, the vip's ID: a vip has exactly one holder.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"vip_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the vip.",
				Validators: []validator.String{
					validators.UUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"instance_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the instance to put the vip on.",
				Validators: []validator.String{
					validators.UUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"take": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Take the vip even if another instance holds it. Only consulted when the attachment is created; without it, attaching a held vip fails rather than stealing it.",
			},
			"holder_instance_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the instance holding the vip now. Differs from instance_id after an instance claimed it; null once it is detached.",
			},
		},
	}
}

func (r *VipAttachmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*beanstack.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Invalid provider configuration",
			"Expected pointer to the beanstack client",
		)

		return
	}

	r.client = client
}

func (r *VipAttachmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan VipAttachmentResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.VipService().AttachVip(ctx, connect.NewRequest(&northbound.AttachVipRequest{
		Identifier: plan.VipID.ValueString(),
		Instance:   plan.InstanceID.ValueString(),
		Take:       plan.Take.ValueBool(),
	}))
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to attach vip", err)
		return
	}

	item, err := findVip(ctx, r.client, plan.VipID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read back attached vip", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read back attached vip", fmt.Sprintf("vip %s was attached but the inspect endpoint does not know it", plan.VipID.ValueString()))
		return
	}

	plan.ID = types.StringValue(item.GetId())
	plan.VipID = types.StringValue(item.GetId())
	plan.HolderInstanceID = optionalString(item.GetHolderInstanceId())

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *VipAttachmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state VipAttachmentResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findVip(ctx, r.client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read vip", err.Error())
		return
	}

	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	if state.InstanceID.IsNull() {
		if item.GetHolderInstanceId() == "" {
			resp.Diagnostics.AddError("vip is not attached", fmt.Sprintf("vip %s is not attached to any instance, so there is no attachment to import", item.GetId()))
			return
		}

		state.InstanceID = types.StringValue(item.GetHolderInstanceId())
	}

	instance, err := findInstance(ctx, r.client, state.InstanceID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read instance", err.Error())
		return
	}

	if instance == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	state.VipID = types.StringValue(item.GetId())

	state.HolderInstanceID = optionalString(item.GetHolderInstanceId())
	if state.Take.IsNull() {
		state.Take = types.BoolValue(false)
	}

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *VipAttachmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *VipAttachmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan VipAttachmentResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findVip(ctx, r.client, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read vip", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read vip", fmt.Sprintf("vip %s no longer exists", plan.ID.ValueString()))
		return
	}

	plan.HolderInstanceID = optionalString(item.GetHolderInstanceId())

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *VipAttachmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state VipAttachmentResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.VipService().DetachVip(ctx, connect.NewRequest(&northbound.DetachVipRequest{
		Identifier: state.VipID.ValueString(),
		Instance:   state.InstanceID.ValueString(),
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return
	}

	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to detach vip", err)
	}
}
