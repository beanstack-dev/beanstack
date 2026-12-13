package resources

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	"fmt"
	beanstack "provider/internal/client"
	"provider/validators"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                   = &VipResource{}
	_ resource.ResourceWithConfigure      = &VipResource{}
	_ resource.ResourceWithValidateConfig = &VipResource{}
	_ resource.ResourceWithImportState    = &VipResource{}
)

func NewVipResource() resource.Resource {
	return &VipResource{}
}

type VipResource struct {
	client *beanstack.Client
}

type VipResourceModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	VipAttributesModel
}

type VipAttributesModel struct {
	NetworkID        types.String `tfsdk:"network_id"`
	Address          types.String `tfsdk:"address"`
	HolderInstanceID types.String `tfsdk:"holder_instance_id"`
	Status           types.String `tfsdk:"status"`
	StatusError      types.String `tfsdk:"status_error"`
}

const (
	vipStatusReady   = "ready"
	vipStatusPending = "pending"
)

func (r *VipResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vip"
}

func (r *VipResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A beanstack floating address. Scoped to a network, it is allocated from that network's subnet and can move between the instances on it; without a network it is an external address, a record only for now. Every change forces a replacement. Which instance holds it is reported, not managed: instances claim vips themselves when they fail over. An attached vip cannot be deleted.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the vip.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the vip.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"network_id": schema.StringAttribute{
				Optional:    true,
				Description: "The ID of the network the vip is scoped to. Omit it for an external vip, which then needs an address.",
				Validators: []validator.String{
					validators.UUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"address": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The IPv4 address. On a scoped vip it defaults to the next free address in the network's subnet; an external vip must set it.",
				Validators: []validator.String{
					validators.Ipv4Address(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"holder_instance_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the instance the vip is attached to. Null while detached. Changes when an instance claims the vip.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "ready once the holder's node has realized the current attachment, pending while a move is still being applied.",
			},
			"status_error": schema.StringAttribute{
				Computed:    true,
				Description: "The last error realizing the attachment, retried until it succeeds. Null while nothing has failed.",
			},
		},
	}
}

func (r *VipResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config VipResourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	external := config.NetworkID.IsNull()
	addressMissing := config.Address.IsNull()

	if external && addressMissing {
		resp.Diagnostics.AddAttributeError(path.Root("address"), "Missing address", "address must be set for an external vip, beanstack has no subnet to allocate from")
	}
}

func (r *VipResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func vipStatusFromProto(status beanstackTypes.VipStatus) (string, error) {
	switch status {
	case beanstackTypes.VipStatus_VIP_STATUS_READY:
		return vipStatusReady, nil
	case beanstackTypes.VipStatus_VIP_STATUS_PENDING:
		return vipStatusPending, nil
	default:
		return "", fmt.Errorf("unknown vip status: %s", status)
	}
}

func findVip(ctx context.Context, client *beanstack.Client, identifier string) (*northbound.InspectVipResponse, error) {
	item, err := client.VipService().InspectVip(ctx, connect.NewRequest(&northbound.InspectVipRequest{
		Identifier: identifier,
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("inspecting vip: %w", err)
	}

	return item.Msg, nil
}

func (r *VipResource) applyResponse(model *VipResourceModel, item *northbound.InspectVipResponse) []error {
	model.ID = types.StringValue(item.GetId())
	model.Name = types.StringValue(item.GetName())

	return model.apply(item)
}

func (model *VipAttributesModel) apply(item *northbound.InspectVipResponse) []error {
	var errs []error

	model.NetworkID = optionalString(item.GetNetworkId())
	model.Address = types.StringValue(item.GetAddress())
	model.HolderInstanceID = optionalString(item.GetHolderInstanceId())
	model.StatusError = optionalString(item.GetStatusError())

	vipStatus, err := vipStatusFromProto(item.GetStatus())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Status = types.StringValue(vipStatus)
	}

	return errs
}

func (r *VipResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan VipResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	createRequest := &northbound.CreateVipRequest{
		Name:    plan.Name.ValueString(),
		Network: plan.NetworkID.ValueString(),
	}

	if !plan.Address.IsUnknown() {
		createRequest.Address = plan.Address.ValueString()
	}

	createResponse, err := r.client.VipService().CreateVip(ctx, connect.NewRequest(createRequest))
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to create vip", err)
		return
	}

	item, err := findVip(ctx, r.client, createResponse.Msg.GetId())
	if err != nil {
		resp.Diagnostics.AddError("failed to read back created vip", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read back created vip", fmt.Sprintf("vip %s was created but the inspect endpoint does not know it", createResponse.Msg.GetId()))
		return
	}

	applyErrs := r.applyResponse(&plan, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map vip response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *VipResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state VipResourceModel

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

	applyErrs := r.applyResponse(&state, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map vip response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *VipResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *VipResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("vip has no in-place updates", "every configurable vip attribute forces a replacement, so an update should never be planned")
}

func (r *VipResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state VipResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.VipService().DeleteVip(ctx, connect.NewRequest(&northbound.DeleteVipRequest{
		Identifier: state.ID.ValueString(),
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return
	}

	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to delete vip", err)
	}
}
