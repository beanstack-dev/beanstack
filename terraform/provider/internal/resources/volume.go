package resources

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	"errors"
	"fmt"
	beanstack "provider/internal/client"
	"provider/validators"
	"time"

	"connectrpc.com/connect"
	"github.com/dustin/go-humanize"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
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
	_ resource.Resource                   = &VolumeResource{}
	_ resource.ResourceWithConfigure      = &VolumeResource{}
	_ resource.ResourceWithValidateConfig = &VolumeResource{}
	_ resource.ResourceWithImportState    = &VolumeResource{}
)

func NewVolumeResource() resource.Resource {
	return &VolumeResource{}
}

type VolumeResource struct {
	client *beanstack.Client
}

type VolumeResourceModel struct {
	ID       types.String   `tfsdk:"id"`
	Name     types.String   `tfsdk:"name"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
	VolumeAttributesModel
}

type VolumeAttributesModel struct {
	PoolID             types.String `tfsdk:"pool_id"`
	Content            types.String `tfsdk:"content"`
	Size               types.String `tfsdk:"size"`
	NodeID             types.String `tfsdk:"node_id"`
	Serial             types.String `tfsdk:"serial"`
	Status             types.String `tfsdk:"status"`
	StatusError        types.String `tfsdk:"status_error"`
	AttachedInstanceID types.String `tfsdk:"attached_instance_id"`
	Destination        types.String `tfsdk:"destination"`
}

const (
	volumeStatusPending  = "pending"
	volumeStatusReady    = "ready"
	volumeStatusDeleting = "deleting"
)

const (
	volumeContentBlock      = "block"
	volumeContentFilesystem = "filesystem"
)

const volumeDefaultTimeout = 5 * time.Minute

const volumeBlockAlignment = 4096

func sizeBytesDiffer(_ context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	stateBytes, err := humanize.ParseBytes(req.StateValue.ValueString())
	if err != nil {
		resp.RequiresReplace = true
		return
	}

	planBytes, err := humanize.ParseBytes(req.PlanValue.ValueString())
	if err != nil {
		resp.RequiresReplace = true
		return
	}

	resp.RequiresReplace = stateBytes != planBytes
}

func (r *VolumeResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_volume"
}

func (r *VolumeResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A beanstack volume in a storage pool. Every change forces a replacement, except respelling size to the same number of bytes. Create waits until the volume is ready and destroy until it is gone; a volume whose driver work keeps failing is retried by beanstack indefinitely, so it surfaces as a timeout carrying the last status_error. An attached volume cannot be deleted. Attaching is not part of this resource.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the volume.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the volume.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"pool_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the pool the volume lives in. The pool must be ready.",
				Validators: []validator.String{
					validators.UUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"content": schema.StringAttribute{
				Required:    true,
				Description: "What the volume holds: block (a raw disk for vms and microvms) or filesystem (a directory for containers).",
				Validators: []validator.String{
					stringvalidator.OneOf(volumeContentBlock, volumeContentFilesystem),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"size": schema.StringAttribute{
				Required:    true,
				Description: "The size of the volume, such as 10Gi. Block volumes must be a multiple of 4096 bytes, so use binary units: 1G is 10^9 bytes and is refused. Respelling the same number of bytes updates in place; any other change forces a replacement. Import writes the size in the largest exact binary unit.",
				Validators: []validator.String{
					validators.ByteSize(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(sizeBytesDiffer, "a different number of bytes forces a replacement", "a different number of bytes forces a replacement"),
				},
			},
			"node_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of the node a volume in a nodelocal pool lives on. Defaults to the only node, when the cluster has exactly one.",
				Validators: []validator.String{
					validators.UUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"serial": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The disk serial a guest finds the volume under in /dev/disk/by-id, at most 20 bytes. Defaults to the first 20 hex characters of the id.",
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 20),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "pending while the driver work is outstanding, ready once it is done, deleting while a delete is outstanding.",
			},
			"status_error": schema.StringAttribute{
				Computed:    true,
				Description: "The last error from the driver, retried until it succeeds. Null while nothing has failed.",
			},
			"attached_instance_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the instance the volume is attached to. Null while detached.",
			},
			"destination": schema.StringAttribute{
				Computed:    true,
				Description: "Where a filesystem volume is mounted inside the container it is attached to. Null while detached, and always null for block volumes.",
			},
		},
		Blocks: map[string]schema.Block{
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Delete: true,
			}),
		},
	}
}

func (r *VolumeResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config VolumeResourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	if config.Content.IsUnknown() || config.Size.IsUnknown() || config.Content.IsNull() || config.Size.IsNull() {
		return
	}

	if config.Content.ValueString() != volumeContentBlock {
		return
	}

	sizeBytes, err := humanize.ParseBytes(config.Size.ValueString())
	if err != nil {
		return
	}

	if sizeBytes%volumeBlockAlignment != 0 {
		resp.Diagnostics.AddAttributeError(path.Root("size"), "Invalid block volume size", fmt.Sprintf("%q is %d bytes, which is not a multiple of %d; block volumes need binary units like 1Gi, not decimal ones like 1G", config.Size.ValueString(), sizeBytes, volumeBlockAlignment))
	}
}

func (r *VolumeResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func volumeContentToProto(content string) (beanstackTypes.VolumeContent, error) {
	switch content {
	case volumeContentBlock:
		return beanstackTypes.VolumeContent_VOLUME_CONTENT_BLOCK, nil
	case volumeContentFilesystem:
		return beanstackTypes.VolumeContent_VOLUME_CONTENT_FILESYSTEM, nil
	default:
		return 0, fmt.Errorf("unknown volume content: %s", content)
	}
}

func volumeContentFromProto(content beanstackTypes.VolumeContent) (string, error) {
	switch content {
	case beanstackTypes.VolumeContent_VOLUME_CONTENT_BLOCK:
		return volumeContentBlock, nil
	case beanstackTypes.VolumeContent_VOLUME_CONTENT_FILESYSTEM:
		return volumeContentFilesystem, nil
	default:
		return "", fmt.Errorf("unknown volume content: %s", content)
	}
}

func volumeStatusFromProto(status beanstackTypes.VolumeStatus) (string, error) {
	switch status {
	case beanstackTypes.VolumeStatus_VOLUME_STATUS_PENDING:
		return volumeStatusPending, nil
	case beanstackTypes.VolumeStatus_VOLUME_STATUS_READY:
		return volumeStatusReady, nil
	case beanstackTypes.VolumeStatus_VOLUME_STATUS_DELETING:
		return volumeStatusDeleting, nil
	default:
		return "", fmt.Errorf("unknown volume status: %s", status)
	}
}

type sizeUnit struct {
	suffix string
	bytes  uint64
}

var sizeUnits = []sizeUnit{
	{suffix: "Ti", bytes: humanize.TiByte},
	{suffix: "Gi", bytes: humanize.GiByte},
	{suffix: "Mi", bytes: humanize.MiByte},
	{suffix: "Ki", bytes: humanize.KiByte},
}

func formatSize(sizeBytes uint64) string {
	for _, unit := range sizeUnits {
		if sizeBytes >= unit.bytes && sizeBytes%unit.bytes == 0 {
			return fmt.Sprintf("%d%s", sizeBytes/unit.bytes, unit.suffix)
		}
	}

	return fmt.Sprintf("%d", sizeBytes)
}

func optionalString(value string) types.String {
	if value == "" {
		return types.StringNull()
	}

	return types.StringValue(value)
}

func findVolume(ctx context.Context, client *beanstack.Client, identifier string) (*northbound.InspectVolumeResponse, error) {
	item, err := client.VolumeService().InspectVolume(ctx, connect.NewRequest(&northbound.InspectVolumeRequest{
		Identifier: identifier,
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("inspecting volume: %w", err)
	}

	return item.Msg, nil
}

func (r *VolumeResource) applyResponse(model *VolumeResourceModel, item *northbound.InspectVolumeResponse) []error {
	model.ID = types.StringValue(item.GetId())
	model.Name = types.StringValue(item.GetName())

	priorSize := model.Size

	errs := model.apply(item)

	if priorSize.IsNull() || priorSize.IsUnknown() {
		return errs
	}

	priorBytes, err := humanize.ParseBytes(priorSize.ValueString())
	if err == nil && priorBytes == item.GetSizeBytes() {
		model.Size = priorSize
	}

	return errs
}

func (model *VolumeAttributesModel) apply(item *northbound.InspectVolumeResponse) []error {
	var errs []error

	model.PoolID = types.StringValue(item.GetPoolId())
	model.Size = types.StringValue(formatSize(item.GetSizeBytes()))
	model.NodeID = optionalString(item.GetNodeId())
	model.Serial = types.StringValue(item.GetSerial())
	model.StatusError = optionalString(item.GetStatusError())
	model.AttachedInstanceID = optionalString(item.GetAttachedInstanceId())
	model.Destination = optionalString(item.GetDestination())

	content, err := volumeContentFromProto(item.GetContent())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Content = types.StringValue(content)
	}

	volumeStatus, err := volumeStatusFromProto(item.GetStatus())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Status = types.StringValue(volumeStatus)
	}

	return errs
}

func volumeWaitError(ctx context.Context, id string, goal string, last *northbound.InspectVolumeResponse, err error) error {
	if ctx.Err() == nil {
		return fmt.Errorf("waiting for volume %s to %s: %w", id, goal, err)
	}

	if last == nil {
		return fmt.Errorf("timed out waiting for volume %s to %s", id, goal)
	}

	lastStatus, statusErr := volumeStatusFromProto(last.GetStatus())
	if statusErr != nil {
		return fmt.Errorf("timed out waiting for volume %s to %s: %w", id, goal, statusErr)
	}

	lastError := last.GetStatusError()
	if lastError == "" {
		lastError = "none"
	}

	return fmt.Errorf("timed out waiting for volume %s to %s (status: %s, last error: %s)", id, goal, lastStatus, lastError)
}

func (r *VolumeResource) waitForReady(ctx context.Context, id string) (*northbound.InspectVolumeResponse, error) {
	var last *northbound.InspectVolumeResponse

	err := poll(ctx, func(ctx context.Context) (bool, error) {
		item, err := findVolume(ctx, r.client, id)
		if err != nil {
			return false, err
		}

		if item == nil {
			return false, errors.New("the volume no longer exists")
		}

		last = item

		switch item.GetStatus() {
		case beanstackTypes.VolumeStatus_VOLUME_STATUS_READY:
			return true, nil
		case beanstackTypes.VolumeStatus_VOLUME_STATUS_PENDING:
			return false, nil
		case beanstackTypes.VolumeStatus_VOLUME_STATUS_DELETING:
			return false, errors.New("the volume is being deleted")
		default:
			return false, fmt.Errorf("unknown volume status: %s", item.GetStatus())
		}
	})
	if err != nil {
		return last, volumeWaitError(ctx, id, "become ready", last, err)
	}

	return last, nil
}

func (r *VolumeResource) waitForGone(ctx context.Context, id string) error {
	var last *northbound.InspectVolumeResponse

	err := poll(ctx, func(ctx context.Context) (bool, error) {
		item, err := findVolume(ctx, r.client, id)
		if err != nil {
			return false, err
		}

		if item == nil {
			return true, nil
		}

		last = item

		return false, nil
	})
	if err != nil {
		return volumeWaitError(ctx, id, "be deleted", last, err)
	}

	return nil
}

func (r *VolumeResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan VolumeResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, volumeDefaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	contentProto, err := volumeContentToProto(plan.Content.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid volume content", err.Error())
		return
	}

	sizeBytes, err := humanize.ParseBytes(plan.Size.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid volume size", err.Error())
		return
	}

	createRequest := &northbound.CreateVolumeRequest{
		Name:      plan.Name.ValueString(),
		Pool:      plan.PoolID.ValueString(),
		SizeBytes: sizeBytes,
		Content:   contentProto,
	}

	if !plan.NodeID.IsUnknown() {
		createRequest.Node = plan.NodeID.ValueString()
	}

	if !plan.Serial.IsUnknown() {
		createRequest.Serial = plan.Serial.ValueString()
	}

	createResponse, err := r.client.VolumeService().CreateVolume(ctx, connect.NewRequest(createRequest))
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to create volume", err)
		return
	}

	plan.ID = types.StringValue(createResponse.Msg.GetId())
	if plan.NodeID.IsUnknown() {
		plan.NodeID = types.StringNull()
	}

	if plan.Serial.IsUnknown() {
		plan.Serial = types.StringNull()
	}

	plan.Status = types.StringValue(volumeStatusPending)
	plan.StatusError = types.StringNull()
	plan.AttachedInstanceID = types.StringNull()
	plan.Destination = types.StringNull()

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, waitErr := r.waitForReady(ctx, createResponse.Msg.GetId())
	if item != nil {
		applyErrs := r.applyResponse(&plan, item)
		for _, applyErr := range applyErrs {
			resp.Diagnostics.AddError("failed to map volume response", applyErr.Error())
		}

		if resp.Diagnostics.HasError() {
			return
		}

		diags = resp.State.Set(ctx, plan)
		resp.Diagnostics.Append(diags...)

		if resp.Diagnostics.HasError() {
			return
		}
	}

	if waitErr != nil {
		resp.Diagnostics.AddError("volume did not become ready", waitErr.Error())
	}
}

func (r *VolumeResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state VolumeResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findVolume(ctx, r.client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read volume", err.Error())
		return
	}

	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	applyErrs := r.applyResponse(&state, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map volume response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *VolumeResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *VolumeResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan VolumeResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findVolume(ctx, r.client, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read volume", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read volume", fmt.Sprintf("volume %s no longer exists", plan.ID.ValueString()))
		return
	}

	applyErrs := r.applyResponse(&plan, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map volume response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *VolumeResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state VolumeResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, volumeDefaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	_, err := r.client.VolumeService().DeleteVolume(ctx, connect.NewRequest(&northbound.DeleteVolumeRequest{
		Identifier: state.ID.ValueString(),
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return
	}

	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to delete volume", err)
		return
	}

	err = r.waitForGone(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("volume was not deleted", err.Error())
	}
}
