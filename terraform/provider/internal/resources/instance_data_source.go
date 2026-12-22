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
	_ datasource.DataSource                     = &InstanceDataSource{}
	_ datasource.DataSourceWithConfigure        = &InstanceDataSource{}
	_ datasource.DataSourceWithConfigValidators = &InstanceDataSource{}
)

func NewInstanceDataSource() datasource.DataSource {
	return &InstanceDataSource{}
}

type InstanceDataSource struct {
	client *beanstack.Client
}

type InstanceDataSourceModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	InstanceAttributesModel
}

func (d *InstanceDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

func cloudInitDataSourceAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Computed:    true,
		Description: "The cloud-init seed. Null when none was given.",
		Attributes: map[string]schema.Attribute{
			"user": schema.StringAttribute{
				Computed:    true,
				Description: "user-data.",
			},
			"meta": schema.StringAttribute{
				Computed:    true,
				Description: "meta-data.",
			},
			"vendor": schema.StringAttribute{
				Computed:    true,
				Description: "vendor-data.",
			},
			"network": schema.StringAttribute{
				Computed:    true,
				Description: "network-config.",
			},
		},
	}
}

func (d *InstanceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An existing beanstack instance, looked up by id or by name. Reports the instance as it is; nothing waits for it to be placed or running.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of the instance. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The name of the instance. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"image": schema.StringAttribute{
				Computed:    true,
				Description: "The image the instance boots from: its name, or its sha256 when it has none.",
			},
			"arch": schema.StringAttribute{
				Computed:    true,
				Description: "The architecture of the instance.",
			},
			"cpu_cores": schema.Int32Attribute{
				Computed:    true,
				Description: "The number of cpu cores.",
			},
			"memory": schema.StringAttribute{
				Computed:    true,
				Description: "The memory, in the largest exact binary unit.",
			},
			"disk": schema.StringAttribute{
				Computed:    true,
				Description: "The size of the root disk, in the largest exact binary unit.",
			},
			"readonly_disk": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the root disk is mounted read-only.",
			},
			"running": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the instance is requested to run. See status for the observed state.",
			},
			"scheduling": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Where the instance may be placed. Null when unconstrained.",
				Attributes: map[string]schema.Attribute{
					"node_pool": schema.StringAttribute{
						Computed:    true,
						Description: "The node pool.",
					},
					"group": schema.StringAttribute{
						Computed:    true,
						Description: "The scheduling group.",
					},
				},
			},
			"container": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Set when the instance is a container.",
				Attributes: map[string]schema.Attribute{
					"process": schema.SingleNestedAttribute{
						Computed:    true,
						Description: "The process, as configured. Null when the image's own is used.",
						Attributes: map[string]schema.Attribute{
							"args": schema.ListAttribute{
								Computed:    true,
								ElementType: types.StringType,
								Description: "The command and its arguments.",
							},
							"cwd": schema.StringAttribute{
								Computed:    true,
								Description: "The working directory.",
							},
							"env": schema.MapAttribute{
								Computed:    true,
								ElementType: types.StringType,
								Description: "Environment variables laid over the image's own.",
							},
							"terminal": schema.BoolAttribute{
								Computed:    true,
								Description: "Whether a terminal is attached.",
							},
							"no_new_privileges": schema.BoolAttribute{
								Computed:    true,
								Description: "Whether the process may gain privileges.",
							},
						},
					},
				},
			},
			"microvm": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Set when the instance is a microvm.",
				Attributes: map[string]schema.Attribute{
					"kernel": schema.StringAttribute{
						Computed:    true,
						Description: "The kernel image: its name, or its sha256 when it has none.",
					},
					"cloud_init": cloudInitDataSourceAttribute(),
				},
			},
			"vm": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Set when the instance is a vm.",
				Attributes: map[string]schema.Attribute{
					"cloud_init": cloudInitDataSourceAttribute(),
				},
			},
			"volume": schema.SetNestedAttribute{
				Computed:    true,
				Description: "The volumes attached to the instance.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"volume_id": schema.StringAttribute{
							Computed:    true,
							Description: "The ID of the volume.",
						},
						"destination": schema.StringAttribute{
							Computed:    true,
							Description: "Where a container mounts the volume. Null for a block volume.",
						},
					},
				},
			},
			"network": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The networks the instance is attached to, in order: the first is eth0.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"network_id": schema.StringAttribute{
							Computed:    true,
							Description: "The ID of the network.",
						},
						"mac_address": schema.StringAttribute{
							Computed:    true,
							Description: "The MAC address of the adapter.",
						},
						"addresses": schema.ListAttribute{
							Computed:    true,
							ElementType: types.StringType,
							Description: "The IP addresses of the adapter.",
						},
						"aliases": schema.ListAttribute{
							Computed:    true,
							ElementType: types.StringType,
							Description: "Extra dns names the instance answers to on this network.",
						},
					},
				},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The observed power state: creating, stopped or running.",
			},
			"reservation_status": schema.StringAttribute{
				Computed:    true,
				Description: "How far creation got: pending, confirmed, dispatched, placed or failed.",
			},
			"reservation_error": schema.StringAttribute{
				Computed:    true,
				Description: "Why creation failed. Null unless reservation_status is failed.",
			},
		},
	}
}

func (d *InstanceDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(
			path.MatchRoot("id"),
			path.MatchRoot("name"),
		),
	}
}

func (d *InstanceDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *InstanceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config InstanceDataSourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	identifier := config.ID.ValueString()
	if identifier == "" {
		identifier = config.Name.ValueString()
	}

	item, err := findInstance(ctx, d.client, identifier)
	if err != nil {
		resp.Diagnostics.AddError("failed to read instance", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("instance not found", fmt.Sprintf("no instance with id or name %q", identifier))
		return
	}

	config.ID = types.StringValue(item.GetId())
	config.Name = types.StringValue(item.GetName())

	applyErrs := config.apply(ctx, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map instance response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	if item.GetSchedulingInfo().GetNodePool() == "" && item.GetSchedulingInfo().GetGroup() == "" {
		config.Scheduling = types.ObjectNull(InstanceSchedulingModel{}.AttributeTypes())
	}

	diags = resp.State.Set(ctx, config)
	resp.Diagnostics.Append(diags...)
}
