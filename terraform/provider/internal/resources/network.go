package resources

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	"errors"
	"fmt"
	beanstack "provider/internal/client"
	"provider/validators"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                     = &NetworkResource{}
	_ resource.ResourceWithConfigure        = &NetworkResource{}
	_ resource.ResourceWithConfigValidators = &NetworkResource{}
	_ resource.ResourceWithValidateConfig   = &NetworkResource{}
	_ resource.ResourceWithImportState      = &NetworkResource{}
	_ resource.ResourceWithModifyPlan       = &NetworkResource{}
)

func NewNetworkResource() resource.Resource {
	return &NetworkResource{}
}

type NetworkResource struct {
	client *beanstack.Client
}

type NetworkResourceModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
	NetworkAttributesModel
}

type NetworkAttributesModel struct {
	Vxlan          types.Object `tfsdk:"vxlan"`
	Vlan           types.Object `tfsdk:"vlan"`
	Local          types.Object `tfsdk:"local"`
	NatEnabled     types.Bool   `tfsdk:"nat_enabled"`
	Subnet         types.String `tfsdk:"subnet"`
	IpamMode       types.String `tfsdk:"ipam_mode"`
	DNSMode        types.String `tfsdk:"dns_mode"`
	DNSNameservers types.List   `tfsdk:"dns_nameservers"`
	NodeID         types.String `tfsdk:"node_id"`
	Status         types.String `tfsdk:"status"`
	StatusError    types.String `tfsdk:"status_error"`
}

const (
	networkStatusReady   = "ready"
	networkStatusPending = "pending"
)

type NetworkVxlanModel struct {
	Fdb types.String `tfsdk:"fdb"`
}

func (NetworkVxlanModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"fdb": types.StringType,
	}
}

type NetworkVlanModel struct {
	VlanID types.Int32 `tfsdk:"vlan_id"`
}

func (NetworkVlanModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"vlan_id": types.Int32Type,
	}
}

func networkLocalAttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{}
}

func (r *NetworkResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network"
}

func (r *NetworkResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A beanstack network. name (while nothing is attached) and dns settings update in place; every other change forces a replacement. A network with attached instances cannot be deleted, so apply replacements while nothing is attached. A dns change is accepted immediately and pushed to the nodes afterwards: status reads pending until every node has it, and nothing waits for that.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the network.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the network. Renaming is only allowed while the network has no attached instances.",
			},
			"nat_enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Give this network outbound internet access via nat.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"subnet": schema.StringAttribute{
				Optional:    true,
				Description: "CIDR subnet for this network, IPv4 (10.66.0.0/24) or IPv6 (fd00:66::/64), one family per network. The pool ipam auto allocates from, and the source of the NAT gateway's address. Required when ipam_mode is auto or nat_enabled is true.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"ipam_mode": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Who assigns addresses on this network: auto (beanstack picks one per adapter), manual (you supply one per adapter) or unmanaged (beanstack assigns none, you own addressing). Defaults to auto when subnet is set, otherwise manual.",
				Validators: []validator.String{
					stringvalidator.OneOf("auto", "manual", "unmanaged"),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"dns_mode": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Which dns servers instances on this network are told about: default (the platform default, currently none), none (never advertise any) or custom (advertise exactly dns_nameservers). Defaults to custom when dns_nameservers is set, otherwise default. Changes apply in place and reach guests at their delivery points: dhcp renew, boot, container create.",
				Validators: []validator.String{
					stringvalidator.OneOf("default", "none", "custom"),
				},
			},
			"dns_nameservers": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "IPv4 dns server addresses to advertise, requires dns_mode custom. Changes apply in place.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
				},
			},
			"node_id": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "local transport only: the ID of the node this network lives on. Defaults to the only node, when the cluster has exactly one.",
				Validators: []validator.String{
					validators.UUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "ready once every node realizing the network has applied its current configuration, pending while a change is still being pushed out. Refresh to observe convergence.",
			},
			"status_error": schema.StringAttribute{
				Computed:    true,
				Description: "The last error pushing the configuration to a node, retried until it succeeds. Null while nothing has failed.",
			},
		},
		Blocks: map[string]schema.Block{
			"vxlan": schema.SingleNestedBlock{
				Description: "vxlan transport: segments reach each other across nodes over a vxlan fabric. Exactly one of vxlan, vlan or local must be set.",
				Attributes: map[string]schema.Attribute{
					"fdb": schema.StringAttribute{
						Optional:    true,
						Computed:    true,
						Default:     stringdefault.StaticString("vtep"),
						Description: "Who owns the forwarding-database entries: vtep (default, beanstack-managed) or evpn (fabric-managed via frr).",
						Validators: []validator.String{
							stringvalidator.OneOf("vtep", "evpn"),
						},
					},
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"vlan": schema.SingleNestedBlock{
				Description: "vlan transport: the network maps to an existing, operator-trunked vlan. Exactly one of vxlan, vlan or local must be set.",
				Attributes: map[string]schema.Attribute{
					"vlan_id": schema.Int32Attribute{
						Optional:    true,
						Description: "The existing, operator-trunked vlan id this network maps to. Required.",
						Validators: []validator.Int32{
							int32validator.Between(1, 4094),
						},
					},
				},
				Validators: []validator.Object{
					objectvalidator.AlsoRequires(path.MatchRelative().AtName("vlan_id")),
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"local": schema.SingleNestedBlock{
				Description: "local transport: a single-node network with no fabric. Exactly one of vxlan, vlan or local must be set.",
				Attributes:  map[string]schema.Attribute{},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *NetworkResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("vxlan"),
			path.MatchRoot("vlan"),
			path.MatchRoot("local"),
		),
	}
}

func (r *NetworkResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *NetworkResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var config NetworkResourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	var plan NetworkResourceModel

	diags = req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	if config.IpamMode.IsNull() && !config.Subnet.IsUnknown() {
		mode := "manual"
		if !config.Subnet.IsNull() {
			mode = "auto"
		}

		diags = resp.Plan.SetAttribute(ctx, path.Root("ipam_mode"), mode)
		resp.Diagnostics.Append(diags...)
	}

	if config.DNSMode.IsNull() && !config.DNSNameservers.IsUnknown() {
		mode := "default"
		if !config.DNSNameservers.IsNull() {
			mode = "custom"
		}

		diags = resp.Plan.SetAttribute(ctx, path.Root("dns_mode"), mode)
		resp.Diagnostics.Append(diags...)
	}
}

func (r *NetworkResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config NetworkResourceModel

	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	if config.NatEnabled.ValueBool() && config.Subnet.IsNull() && !config.Subnet.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("subnet"), "Missing subnet", "subnet is required when nat_enabled is true")
	}

	nodeSet := !config.NodeID.IsNull() && !config.NodeID.IsUnknown()
	if nodeSet && config.Local.IsNull() && !config.Local.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("node_id"), "Invalid node_id", "node_id only applies to local transport networks")
	}
}

func ipamModeToProto(mode string) (beanstackTypes.IpamMode, error) {
	switch mode {
	case "auto":
		return beanstackTypes.IpamMode_IPAM_MODE_AUTO, nil
	case "manual":
		return beanstackTypes.IpamMode_IPAM_MODE_MANUAL, nil
	case "unmanaged":
		return beanstackTypes.IpamMode_IPAM_MODE_UNMANAGED, nil
	default:
		return 0, fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func ipamModeFromProto(mode beanstackTypes.IpamMode) (string, error) {
	switch mode {
	case beanstackTypes.IpamMode_IPAM_MODE_AUTO:
		return "auto", nil
	case beanstackTypes.IpamMode_IPAM_MODE_MANUAL:
		return "manual", nil
	case beanstackTypes.IpamMode_IPAM_MODE_UNMANAGED:
		return "unmanaged", nil
	default:
		return "", fmt.Errorf("unknown ipam mode: %s", mode)
	}
}

func dnsModeToProto(mode string) (beanstackTypes.DnsMode, error) {
	switch mode {
	case "default":
		return beanstackTypes.DnsMode_DNS_MODE_DEFAULT, nil
	case "none":
		return beanstackTypes.DnsMode_DNS_MODE_NONE, nil
	case "custom":
		return beanstackTypes.DnsMode_DNS_MODE_CUSTOM, nil
	default:
		return 0, fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func dnsModeFromProto(mode beanstackTypes.DnsMode) (string, error) {
	switch mode {
	case beanstackTypes.DnsMode_DNS_MODE_DEFAULT:
		return "default", nil
	case beanstackTypes.DnsMode_DNS_MODE_NONE:
		return "none", nil
	case beanstackTypes.DnsMode_DNS_MODE_CUSTOM:
		return "custom", nil
	default:
		return "", fmt.Errorf("unknown dns mode: %s", mode)
	}
}

func networkStatusFromProto(status beanstackTypes.NetworkStatus) (string, error) {
	switch status {
	case beanstackTypes.NetworkStatus_NETWORK_STATUS_READY:
		return networkStatusReady, nil
	case beanstackTypes.NetworkStatus_NETWORK_STATUS_PENDING:
		return networkStatusPending, nil
	default:
		return "", fmt.Errorf("unknown network status: %s", status)
	}
}

type transport interface {
	request(ctx context.Context) (*northbound.CreateNetworkRequest, error)
}

type vxlanTransport struct {
	object types.Object
}

func (t vxlanTransport) request(ctx context.Context) (*northbound.CreateNetworkRequest, error) {
	var model NetworkVxlanModel

	diags := t.object.As(ctx, &model, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, fmt.Errorf("reading vxlan configuration: %v", diags.Errors())
	}

	vxlan := &northbound.VxlanTransport{}

	switch model.Fdb.ValueString() {
	case "vtep":
		vxlan.Fdb = &northbound.VxlanTransport_Vtep{Vtep: &northbound.VtepFdb{}}
	case "evpn":
		vxlan.Fdb = &northbound.VxlanTransport_Evpn{Evpn: &northbound.EvpnFdb{}}
	default:
		return nil, fmt.Errorf("unknown fdb %q, expected vtep or evpn", model.Fdb.ValueString())
	}

	return &northbound.CreateNetworkRequest{
		Transport: &northbound.CreateNetworkRequest_Vxlan{Vxlan: vxlan},
	}, nil
}

type vlanTransport struct {
	object types.Object
}

func (t vlanTransport) request(ctx context.Context) (*northbound.CreateNetworkRequest, error) {
	var model NetworkVlanModel

	diags := t.object.As(ctx, &model, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, fmt.Errorf("reading vlan configuration: %v", diags.Errors())
	}

	return &northbound.CreateNetworkRequest{
		Transport: &northbound.CreateNetworkRequest_Vlan{
			Vlan: &northbound.VlanTransport{VlanId: uint32(model.VlanID.ValueInt32())}, //nolint:gosec // The schema validates vlan_id between 1 and 4094.
		},
	}, nil
}

type localTransport struct{}

func (localTransport) request(_ context.Context) (*northbound.CreateNetworkRequest, error) {
	return &northbound.CreateNetworkRequest{
		Transport: &northbound.CreateNetworkRequest_Local{
			Local: &northbound.LocalTransport{},
		},
	}, nil
}

func getTransport(plan *NetworkResourceModel) (transport, error) {
	switch {
	case !plan.Vxlan.IsNull():
		return vxlanTransport{object: plan.Vxlan}, nil
	case !plan.Vlan.IsNull():
		return vlanTransport{object: plan.Vlan}, nil
	case !plan.Local.IsNull():
		return localTransport{}, nil
	default:
		return nil, errors.New("exactly one of vxlan, vlan or local must be set")
	}
}

func findNetwork(ctx context.Context, client *beanstack.Client, identifier string) (*northbound.InspectNetworkResponse, error) {
	item, err := client.NetworkService().InspectNetwork(ctx, connect.NewRequest(&northbound.InspectNetworkRequest{
		Identifier: identifier,
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("inspecting network: %w", err)
	}

	return item.Msg, nil
}

func (r *NetworkResource) applyResponse(ctx context.Context, model *NetworkResourceModel, item *northbound.InspectNetworkResponse) []error {
	model.ID = types.StringValue(item.GetId())
	model.Name = types.StringValue(item.GetName())

	return model.apply(ctx, item)
}

func (model *NetworkAttributesModel) apply(ctx context.Context, item *northbound.InspectNetworkResponse) []error {
	var errs []error

	model.NatEnabled = types.BoolValue(item.GetNatEnabled())

	model.Vxlan = types.ObjectNull(NetworkVxlanModel{}.AttributeTypes())
	model.Vlan = types.ObjectNull(NetworkVlanModel{}.AttributeTypes())
	model.Local = types.ObjectNull(networkLocalAttributeTypes())

	switch transport := item.GetTransport().(type) {
	case *northbound.InspectNetworkResponse_Vxlan:
		fdb := ""

		switch transport.Vxlan.GetFdb().(type) {
		case *northbound.VxlanTransport_Vtep:
			fdb = "vtep"
		case *northbound.VxlanTransport_Evpn:
			fdb = "evpn"
		default:
			errs = append(errs, fmt.Errorf("unknown vxlan fdb: %T", transport.Vxlan.GetFdb()))
		}

		if fdb != "" {
			object, diags := types.ObjectValue(NetworkVxlanModel{}.AttributeTypes(), map[string]attr.Value{
				"fdb": types.StringValue(fdb),
			})
			for _, diagnostic := range diags.Errors() {
				errs = append(errs, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
			}

			model.Vxlan = object
		}

	case *northbound.InspectNetworkResponse_Vlan:
		object, diags := types.ObjectValue(NetworkVlanModel{}.AttributeTypes(), map[string]attr.Value{
			"vlan_id": types.Int32Value(int32(transport.Vlan.GetVlanId())), //nolint:gosec // The server validates vlan ids between 1 and 4094.
		})
		for _, diagnostic := range diags.Errors() {
			errs = append(errs, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
		}

		model.Vlan = object

	case *northbound.InspectNetworkResponse_Local:
		object, diags := types.ObjectValue(networkLocalAttributeTypes(), map[string]attr.Value{})
		for _, diagnostic := range diags.Errors() {
			errs = append(errs, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
		}

		model.Local = object

	default:
		errs = append(errs, fmt.Errorf("unknown transport: %T", item.GetTransport()))
	}

	if item.GetSubnet() == "" {
		model.Subnet = types.StringNull()
	} else {
		model.Subnet = types.StringValue(item.GetSubnet())
	}

	ipamMode, err := ipamModeFromProto(item.GetIpamMode())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.IpamMode = types.StringValue(ipamMode)
	}

	dnsMode, err := dnsModeFromProto(item.GetDnsMode())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.DNSMode = types.StringValue(dnsMode)
	}

	if len(item.GetDnsNameservers()) == 0 {
		model.DNSNameservers = types.ListNull(types.StringType)
	} else {
		nameservers, diags := types.ListValueFrom(ctx, types.StringType, item.GetDnsNameservers())
		for _, diagnostic := range diags.Errors() {
			errs = append(errs, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
		}

		model.DNSNameservers = nameservers
	}

	if item.GetNodeId() == "" {
		model.NodeID = types.StringNull()
	} else {
		model.NodeID = types.StringValue(item.GetNodeId())
	}

	networkStatus, err := networkStatusFromProto(item.GetStatus())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Status = types.StringValue(networkStatus)
	}

	if item.GetStatusError() == "" {
		model.StatusError = types.StringNull()
	} else {
		model.StatusError = types.StringValue(item.GetStatusError())
	}

	return errs
}

func (r *NetworkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan NetworkResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ipamMode := plan.IpamMode
	if ipamMode.IsUnknown() {
		if plan.Subnet.IsNull() {
			ipamMode = types.StringValue("manual")
		} else {
			ipamMode = types.StringValue("auto")
		}
	}

	dnsMode := plan.DNSMode
	if dnsMode.IsUnknown() {
		if plan.DNSNameservers.IsNull() {
			dnsMode = types.StringValue("default")
		} else {
			dnsMode = types.StringValue("custom")
		}
	}

	transport, err := getTransport(&plan)
	if err != nil {
		resp.Diagnostics.AddError("invalid transport configuration", err.Error())
		return
	}

	createRequest, err := transport.request(ctx)
	if err != nil {
		resp.Diagnostics.AddError("invalid transport configuration", err.Error())
		return
	}

	ipamModeProto, err := ipamModeToProto(ipamMode.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid ipam mode", err.Error())
		return
	}

	dnsModeProto, err := dnsModeToProto(dnsMode.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid dns mode", err.Error())
		return
	}

	var nameservers []string
	if !plan.DNSNameservers.IsNull() {
		diags = plan.DNSNameservers.ElementsAs(ctx, &nameservers, false)
		resp.Diagnostics.Append(diags...)

		if resp.Diagnostics.HasError() {
			return
		}
	}

	createRequest.Name = plan.Name.ValueString()
	createRequest.NatEnabled = plan.NatEnabled.ValueBool()
	createRequest.Subnet = plan.Subnet.ValueString()
	createRequest.IpamMode = ipamModeProto
	createRequest.DnsMode = dnsModeProto

	createRequest.DnsNameservers = nameservers
	if !plan.NodeID.IsUnknown() {
		createRequest.Node = plan.NodeID.ValueString()
	}

	createResponse, err := r.client.NetworkService().CreateNetwork(ctx, connect.NewRequest(createRequest))
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to create network", err)
		return
	}

	plan.ID = types.StringValue(createResponse.Msg.GetId())
	plan.IpamMode = ipamMode

	plan.DNSMode = dnsMode
	if plan.NodeID.IsUnknown() {
		plan.NodeID = types.StringNull()
	}

	plan.Status = types.StringValue(networkStatusReady)
	plan.StatusError = types.StringNull()

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findNetwork(ctx, r.client, createResponse.Msg.GetId())
	if err != nil {
		resp.Diagnostics.AddError("failed to read back created network", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read back created network", fmt.Sprintf("network %s was created but the inspect endpoint does not know it", createResponse.Msg.GetId()))
		return
	}

	applyErrs := r.applyResponse(ctx, &plan, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map network response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *NetworkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state NetworkResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findNetwork(ctx, r.client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read network", err.Error())
		return
	}

	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	applyErrs := r.applyResponse(ctx, &state, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map network response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *NetworkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *NetworkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan NetworkResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	var state NetworkResourceModel

	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	modifyRequest := &northbound.ModifyNetworkRequest{
		Identifier: state.ID.ValueString(),
	}

	if !plan.Name.Equal(state.Name) {
		name := plan.Name.ValueString()
		modifyRequest.Name = &name
	}

	if !plan.DNSMode.Equal(state.DNSMode) || !plan.DNSNameservers.Equal(state.DNSNameservers) {
		dnsModeProto, err := dnsModeToProto(plan.DNSMode.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("invalid dns mode", err.Error())
			return
		}

		var nameservers []string
		if !plan.DNSNameservers.IsNull() {
			diags = plan.DNSNameservers.ElementsAs(ctx, &nameservers, false)
			resp.Diagnostics.Append(diags...)

			if resp.Diagnostics.HasError() {
				return
			}
		}

		modifyRequest.Dns = &northbound.DnsConfig{
			DnsMode:        dnsModeProto,
			DnsNameservers: nameservers,
		}
	}

	_, err := r.client.NetworkService().ModifyNetwork(ctx, connect.NewRequest(modifyRequest))
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to modify network", err)
		return
	}

	item, err := findNetwork(ctx, r.client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read back modified network", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read back modified network", fmt.Sprintf("network %s was modified but the inspect endpoint does not know it", state.ID.ValueString()))
		return
	}

	applyErrs := r.applyResponse(ctx, &plan, item)
	for _, applyErr := range applyErrs {
		resp.Diagnostics.AddError("failed to map network response", applyErr.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

func (r *NetworkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state NetworkResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.NetworkService().DeleteNetwork(ctx, connect.NewRequest(&northbound.DeleteNetworkRequest{
		Identifier: state.ID.ValueString(),
	}))
	if err != nil && connect.CodeOf(err) != connect.CodeNotFound {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to delete network", err)
	}
}
