package resources

import (
	"context"
	"fmt"
	beanstack "provider/internal/client"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource                     = &PoolDataSource{}
	_ datasource.DataSourceWithConfigure        = &PoolDataSource{}
	_ datasource.DataSourceWithConfigValidators = &PoolDataSource{}
)

func NewPoolDataSource() datasource.DataSource {
	return &PoolDataSource{}
}

type PoolDataSource struct {
	client *beanstack.Client
}

type PoolDataSourceModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	PoolAttributesModel
}

func (d *PoolDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_pool"
}

func (d *PoolDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An existing beanstack storage pool, looked up by id or by name. Reports the pool as it is, pending included; nothing waits for it to become ready.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of the pool. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The name of the pool. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"local": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Set when the pool uses the local driver.",
				Attributes:  map[string]schema.Attribute{},
			},
			"scope": schema.StringAttribute{
				Computed:    true,
				Description: "Where the pool's volumes can attach: distributed (any node) or nodelocal (the one node each volume lives on).",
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
	}
}

func (d *PoolDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(
			path.MatchRoot("id"),
			path.MatchRoot("name"),
		),
	}
}

func (d *PoolDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

	d.client = client
}

func (d *PoolDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config PoolDataSourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	identifier := config.Id.ValueString()
	if identifier == "" {
		identifier = config.Name.ValueString()
	}

	item, err := findPool(ctx, d.client, identifier)
	if err != nil {
		resp.Diagnostics.AddError("failed to read pool", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("pool not found", fmt.Sprintf("no pool with id or name %q", identifier))
		return
	}

	config.Id = types.StringValue(item.GetId())
	config.Name = types.StringValue(item.GetName())

	applyErrs := config.PoolAttributesModel.apply(item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map pool response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, config)
	resp.Diagnostics.Append(diags...)
}
