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
	_ datasource.DataSource                     = &VipDataSource{}
	_ datasource.DataSourceWithConfigure        = &VipDataSource{}
	_ datasource.DataSourceWithConfigValidators = &VipDataSource{}
)

func NewVipDataSource() datasource.DataSource {
	return &VipDataSource{}
}

type VipDataSource struct {
	client *beanstack.Client
}

type VipDataSourceModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	VipAttributesModel
}

func (d *VipDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vip"
}

func (d *VipDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An existing beanstack vip, looked up by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of the vip. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The name of the vip. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"network_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the network the vip is scoped to. Null for an external vip.",
			},
			"address": schema.StringAttribute{
				Computed:    true,
				Description: "The IPv4 address.",
			},
			"holder_instance_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the instance the vip is attached to. Null while detached.",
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

func (d *VipDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(
			path.MatchRoot("id"),
			path.MatchRoot("name"),
		),
	}
}

func (d *VipDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *VipDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config VipDataSourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	identifier := config.Id.ValueString()
	if identifier == "" {
		identifier = config.Name.ValueString()
	}

	item, err := findVip(ctx, d.client, identifier)
	if err != nil {
		resp.Diagnostics.AddError("failed to read vip", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("vip not found", fmt.Sprintf("no vip with id or name %q", identifier))
		return
	}

	config.Id = types.StringValue(item.GetId())
	config.Name = types.StringValue(item.GetName())

	applyErrs := config.VipAttributesModel.apply(item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map vip response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, config)
	resp.Diagnostics.Append(diags...)
}
