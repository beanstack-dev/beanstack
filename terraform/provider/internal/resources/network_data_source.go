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
	_ datasource.DataSource                     = &NetworkDataSource{}
	_ datasource.DataSourceWithConfigure        = &NetworkDataSource{}
	_ datasource.DataSourceWithConfigValidators = &NetworkDataSource{}
)

func NewNetworkDataSource() datasource.DataSource {
	return &NetworkDataSource{}
}

type NetworkDataSource struct {
	client *beanstack.Client
}

type NetworkDataSourceModel struct {
	Id   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	NetworkAttributesModel
}

func (d *NetworkDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network"
}

func (d *NetworkDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An existing beanstack network, looked up by id or by name.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The ID of the network. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The name of the network. Exactly one of id or name must be set.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
			},
			"vxlan": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Set when the network uses vxlan transport.",
				Attributes: map[string]schema.Attribute{
					"fdb": schema.StringAttribute{
						Computed:    true,
						Description: "Who owns the forwarding-database entries: vtep or evpn.",
					},
				},
			},
			"vlan": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Set when the network maps to an operator-trunked vlan.",
				Attributes: map[string]schema.Attribute{
					"vlan_id": schema.Int32Attribute{
						Computed:    true,
						Description: "The vlan id this network maps to.",
					},
				},
			},
			"local": schema.SingleNestedAttribute{
				Computed:    true,
				Description: "Set when the network is a single-node network with no fabric.",
				Attributes:  map[string]schema.Attribute{},
			},
			"nat_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether this network has outbound internet access via nat.",
			},
			"subnet": schema.StringAttribute{
				Computed:    true,
				Description: "CIDR subnet of this network, IPv4 or IPv6. Null on a network without addressing.",
			},
			"ipam_mode": schema.StringAttribute{
				Computed:    true,
				Description: "Who assigns addresses on this network: auto, manual or unmanaged.",
			},
			"dns_mode": schema.StringAttribute{
				Computed:    true,
				Description: "Which dns servers instances on this network are told about: default, none or custom.",
			},
			"dns_nameservers": schema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "IPv4 dns server addresses advertised when dns_mode is custom.",
			},
			"node_id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the node a local transport network lives on.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "ready once every node realizing the network has applied its current configuration, pending while a change is still being pushed out.",
			},
			"status_error": schema.StringAttribute{
				Computed:    true,
				Description: "The last error pushing the configuration to a node, retried until it succeeds. Null while nothing has failed.",
			},
		},
	}
}

func (d *NetworkDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(
			path.MatchRoot("id"),
			path.MatchRoot("name"),
		),
	}
}

func (d *NetworkDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *NetworkDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config NetworkDataSourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	identifier := config.Id.ValueString()
	if identifier == "" {
		identifier = config.Name.ValueString()
	}

	item, err := findNetwork(ctx, d.client, identifier)
	if err != nil {
		resp.Diagnostics.AddError("failed to read network", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("network not found", fmt.Sprintf("no network with id or name %q", identifier))
		return
	}

	config.Id = types.StringValue(item.GetId())
	config.Name = types.StringValue(item.GetName())

	applyErrs := config.NetworkAttributesModel.apply(ctx, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map network response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, config)
	resp.Diagnostics.Append(diags...)
}
