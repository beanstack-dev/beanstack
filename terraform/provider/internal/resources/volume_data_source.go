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
	_ datasource.DataSource                     = &VolumeDataSource{}
	_ datasource.DataSourceWithConfigure        = &VolumeDataSource{}
	_ datasource.DataSourceWithConfigValidators = &VolumeDataSource{}
)

func NewVolumeDataSource() datasource.DataSource {
	return &VolumeDataSource{}
}

type VolumeDataSource struct {
	client *beanstack.Client
}

type VolumeDataSourceModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	VolumeAttributesModel
}

func (d *VolumeDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_volume"
}

func (d *VolumeDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An existing beanstack volume, looked up by id or by name. Reports the volume as it is, pending included; nothing waits for it to become ready.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of the volume. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The name of the volume. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"pool_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the pool the volume lives in.",
			},
			"content": schema.StringAttribute{
				Computed:    true,
				Description: "What the volume holds: block or filesystem.",
			},
			"size": schema.StringAttribute{
				Computed:    true,
				Description: "The size of the volume in the largest exact binary unit, such as 10Gi.",
			},
			"node_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the node a volume in a nodelocal pool lives on.",
			},
			"serial": schema.StringAttribute{
				Computed:    true,
				Description: "The disk serial a guest finds the volume under in /dev/disk/by-id.",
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
				Description: "Where a filesystem volume is mounted inside the container it is attached to. Null while detached.",
			},
		},
	}
}

func (d *VolumeDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(
			path.MatchRoot("id"),
			path.MatchRoot("name"),
		),
	}
}

func (d *VolumeDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *VolumeDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config VolumeDataSourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	identifier := config.Id.ValueString()
	if identifier == "" {
		identifier = config.Name.ValueString()
	}

	item, err := findVolume(ctx, d.client, identifier)
	if err != nil {
		resp.Diagnostics.AddError("failed to read volume", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("volume not found", fmt.Sprintf("no volume with id or name %q", identifier))
		return
	}

	config.Id = types.StringValue(item.GetId())
	config.Name = types.StringValue(item.GetName())

	applyErrs := config.VolumeAttributesModel.apply(item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map volume response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, config)
	resp.Diagnostics.Append(diags...)
}
