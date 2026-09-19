package resources

import (
	"context"
	beanstack "provider/internal/client"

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

var _ resource.Resource = &PoolResource{}
var _ resource.ResourceWithConfigure = &PoolResource{}
var _ resource.ResourceWithConfigValidators = &PoolResource{}

func NewPoolResource() resource.Resource {
	return &PoolResource{}
}

type PoolResource struct {
	client *beanstack.Client
}

type PoolResourceModel struct {
	Id          types.String   `tfsdk:"id"`
	Name        types.String   `tfsdk:"name"`
	Local       types.Object   `tfsdk:"local"`
	Scope       types.String   `tfsdk:"scope"`
	Status      types.String   `tfsdk:"status"`
	StatusError types.String   `tfsdk:"status_error"`
	Timeouts    timeouts.Value `tfsdk:"timeouts"`
}

const (
	poolStatusPending  = "pending"
	poolStatusReady    = "ready"
	poolStatusDeleting = "deleting"
)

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

func (r *PoolResource) Create(_ context.Context, _ resource.CreateRequest, resp *resource.CreateResponse) {
	resp.Diagnostics.AddError("Not implemented", "Create is not implemented")
}

func (r *PoolResource) Read(_ context.Context, _ resource.ReadRequest, resp *resource.ReadResponse) {
	resp.Diagnostics.AddError("Not implemented", "Read is not implemented")
}

func (r *PoolResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Not implemented", "Update is not implemented")
}

func (r *PoolResource) Delete(_ context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddError("Not implemented", "Delete is not implemented")
}
