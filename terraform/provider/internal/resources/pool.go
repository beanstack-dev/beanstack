package resources

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	"errors"
	"fmt"
	beanstack "provider/internal/client"
	"time"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                     = &PoolResource{}
	_ resource.ResourceWithConfigure        = &PoolResource{}
	_ resource.ResourceWithConfigValidators = &PoolResource{}
	_ resource.ResourceWithImportState      = &PoolResource{}
)

func NewPoolResource() resource.Resource {
	return &PoolResource{}
}

type PoolResource struct {
	client *beanstack.Client
}

type PoolResourceModel struct {
	ID       types.String   `tfsdk:"id"`
	Name     types.String   `tfsdk:"name"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
	PoolAttributesModel
}

type PoolAttributesModel struct {
	Local       types.Object `tfsdk:"local"`
	Scope       types.String `tfsdk:"scope"`
	Status      types.String `tfsdk:"status"`
	StatusError types.String `tfsdk:"status_error"`
}

const (
	poolStatusPending  = "pending"
	poolStatusReady    = "ready"
	poolStatusDeleting = "deleting"
)

const poolDefaultTimeout = 5 * time.Minute

const (
	poolScopeDistributed = "distributed"
	poolScopeNodeLocal   = "nodelocal"
)

func poolLocalAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{}
}

func (r *PoolResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pool"
}

func (r *PoolResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A beanstack storage pool. Every change forces a replacement. Create waits until the pool is ready and destroy until it is gone; a pool whose driver work keeps failing is retried by beanstack indefinitely, so it surfaces as a timeout carrying the last status_error. A pool that still has volumes cannot be deleted.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the pool.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the pool.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"scope": schema.StringAttribute{
				Computed:    true,
				Description: "Where the pool's volumes can attach, derived from the driver: distributed (any node) or nodelocal (the one node each volume lives on).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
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
		},
		Blocks: map[string]schema.Block{
			"local": schema.SingleNestedBlock{
				Description: "local driver: node-local sparse files, each volume lives on one node. Exactly one driver must be set; local is the only one the provider supports.",
				Attributes:  map[string]schema.Attribute{},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Delete: true,
			}),
		},
	}
}

func (r *PoolResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("local"),
		),
	}
}

func (r *PoolResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func poolScopeFromProto(scope beanstackTypes.PoolScope) (string, error) {
	switch scope {
	case beanstackTypes.PoolScope_POOL_SCOPE_DISTRIBUTED:
		return poolScopeDistributed, nil
	case beanstackTypes.PoolScope_POOL_SCOPE_NODE_LOCAL:
		return poolScopeNodeLocal, nil
	default:
		return "", fmt.Errorf("unknown pool scope: %s", scope)
	}
}

func poolStatusFromProto(status beanstackTypes.PoolStatus) (string, error) {
	switch status {
	case beanstackTypes.PoolStatus_POOL_STATUS_PENDING:
		return poolStatusPending, nil
	case beanstackTypes.PoolStatus_POOL_STATUS_READY:
		return poolStatusReady, nil
	case beanstackTypes.PoolStatus_POOL_STATUS_DELETING:
		return poolStatusDeleting, nil
	default:
		return "", fmt.Errorf("unknown pool status: %s", status)
	}
}

type poolDriver interface {
	request(ctx context.Context) (*northbound.CreatePoolRequest, error)
}

type localPoolDriver struct{}

func (localPoolDriver) request(_ context.Context) (*northbound.CreatePoolRequest, error) {
	return &northbound.CreatePoolRequest{
		Driver: &northbound.CreatePoolRequest_Local{
			Local: &northbound.LocalDriver{},
		},
	}, nil
}

func getPoolDriver(plan *PoolResourceModel) (poolDriver, error) {
	switch {
	case !plan.Local.IsNull():
		return localPoolDriver{}, nil
	default:
		return nil, errors.New("exactly one driver must be set")
	}
}

func findPool(ctx context.Context, client *beanstack.Client, identifier string) (*northbound.InspectPoolResponse, error) {
	item, err := client.PoolService().InspectPool(ctx, connect.NewRequest(&northbound.InspectPoolRequest{
		Identifier: identifier,
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("inspecting pool: %w", err)
	}

	return item.Msg, nil
}

func (r *PoolResource) applyResponse(model *PoolResourceModel, item *northbound.InspectPoolResponse) []error {
	model.ID = types.StringValue(item.GetId())
	model.Name = types.StringValue(item.GetName())

	return model.apply(item)
}

func (model *PoolAttributesModel) apply(item *northbound.InspectPoolResponse) []error {
	var errs []error

	model.Local = types.ObjectNull(poolLocalAttributeTypes())

	switch item.GetDetails().(type) {
	case *northbound.InspectPoolResponse_Local:
		object, diags := types.ObjectValue(poolLocalAttributeTypes(), map[string]attr.Value{})
		for _, diagnostic := range diags.Errors() {
			errs = append(errs, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
		}

		model.Local = object

	case *northbound.InspectPoolResponse_Ceph:
		errs = append(errs, fmt.Errorf("pool %s uses the ceph driver, which the provider does not support", item.GetId()))

	default:
		errs = append(errs, fmt.Errorf("unknown pool driver: %T", item.GetDetails()))
	}

	scope, err := poolScopeFromProto(item.GetScope())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Scope = types.StringValue(scope)
	}

	poolStatus, err := poolStatusFromProto(item.GetStatus())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Status = types.StringValue(poolStatus)
	}

	if item.GetStatusError() == "" {
		model.StatusError = types.StringNull()
	} else {
		model.StatusError = types.StringValue(item.GetStatusError())
	}

	return errs
}

func poolWaitError(ctx context.Context, id string, goal string, last *northbound.InspectPoolResponse, err error) error {
	if ctx.Err() == nil {
		return fmt.Errorf("waiting for pool %s to %s: %w", id, goal, err)
	}

	if last == nil {
		return fmt.Errorf("timed out waiting for pool %s to %s", id, goal)
	}

	lastStatus, statusErr := poolStatusFromProto(last.GetStatus())
	if statusErr != nil {
		return fmt.Errorf("timed out waiting for pool %s to %s: %w", id, goal, statusErr)
	}

	lastError := last.GetStatusError()
	if lastError == "" {
		lastError = "none"
	}

	return fmt.Errorf("timed out waiting for pool %s to %s (status: %s, last error: %s)", id, goal, lastStatus, lastError)
}

func (r *PoolResource) waitForReady(ctx context.Context, id string) (*northbound.InspectPoolResponse, error) {
	var last *northbound.InspectPoolResponse

	err := poll(ctx, func(ctx context.Context) (bool, error) {
		item, err := findPool(ctx, r.client, id)
		if err != nil {
			return false, err
		}

		if item == nil {
			return false, errors.New("the pool no longer exists")
		}

		last = item

		switch item.GetStatus() {
		case beanstackTypes.PoolStatus_POOL_STATUS_READY:
			return true, nil
		case beanstackTypes.PoolStatus_POOL_STATUS_PENDING:
			return false, nil
		case beanstackTypes.PoolStatus_POOL_STATUS_DELETING:
			return false, errors.New("the pool is being deleted")
		default:
			return false, fmt.Errorf("unknown pool status: %s", item.GetStatus())
		}
	})
	if err != nil {
		return last, poolWaitError(ctx, id, "become ready", last, err)
	}

	return last, nil
}

func (r *PoolResource) waitForGone(ctx context.Context, id string) error {
	var last *northbound.InspectPoolResponse

	err := poll(ctx, func(ctx context.Context) (bool, error) {
		item, err := findPool(ctx, r.client, id)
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
		return poolWaitError(ctx, id, "be deleted", last, err)
	}

	return nil
}

func (r *PoolResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PoolResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, poolDefaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	driver, err := getPoolDriver(&plan)
	if err != nil {
		resp.Diagnostics.AddError("invalid driver configuration", err.Error())
		return
	}

	createRequest, err := driver.request(ctx)
	if err != nil {
		resp.Diagnostics.AddError("invalid driver configuration", err.Error())
		return
	}

	createRequest.Name = plan.Name.ValueString()

	createResponse, err := r.client.PoolService().CreatePool(ctx, connect.NewRequest(createRequest))
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to create pool", err)
		return
	}

	plan.ID = types.StringValue(createResponse.Msg.GetId())
	plan.Scope = types.StringNull()
	plan.Status = types.StringValue(poolStatusPending)
	plan.StatusError = types.StringNull()

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, waitErr := r.waitForReady(ctx, createResponse.Msg.GetId())
	if item != nil {
		applyErrs := r.applyResponse(&plan, item)
		for _, applyErr := range applyErrs {
			resp.Diagnostics.AddError("failed to map pool response", applyErr.Error())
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
		resp.Diagnostics.AddError("pool did not become ready", waitErr.Error())
	}
}

func (r *PoolResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PoolResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findPool(ctx, r.client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read pool", err.Error())
		return
	}

	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	applyErrs := r.applyResponse(&state, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map pool response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *PoolResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *PoolResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan PoolResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findPool(ctx, r.client, plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read pool", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read pool", fmt.Sprintf("pool %s no longer exists", plan.ID.ValueString()))
		return
	}

	applyErrs := r.applyResponse(&plan, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map pool response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *PoolResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PoolResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, poolDefaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	_, err := r.client.PoolService().DeletePool(ctx, connect.NewRequest(&northbound.DeletePoolRequest{
		Identifier: state.ID.ValueString(),
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return
	}

	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to delete pool", err)
		return
	}

	err = r.waitForGone(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("pool was not deleted", err.Error())
	}
}
