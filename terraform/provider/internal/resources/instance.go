package resources

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	"errors"
	"fmt"
	"net"
	beanstack "provider/internal/client"
	"provider/validators"
	"time"

	"connectrpc.com/connect"
	"github.com/The127/go-random"

	"github.com/dustin/go-humanize"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                     = &InstanceResource{}
	_ resource.ResourceWithConfigure        = &InstanceResource{}
	_ resource.ResourceWithConfigValidators = &InstanceResource{}
	_ resource.ResourceWithImportState      = &InstanceResource{}
)

func NewInstanceResource() resource.Resource {
	return &InstanceResource{
		random: random.NewCryptoRandom(),
	}
}

type InstanceResource struct {
	client *beanstack.Client
	random random.Service
}

type InstanceResourceModel struct {
	ID       types.String   `tfsdk:"id"`
	Name     types.String   `tfsdk:"name"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
	InstanceAttributesModel
	AllowStoppingForUpdate types.Bool `tfsdk:"allow_stopping_for_update"`
}

type InstanceAttributesModel struct {
	Image             types.String `tfsdk:"image"`
	Arch              types.String `tfsdk:"arch"`
	CPUCores          types.Int32  `tfsdk:"cpu_cores"`
	Memory            types.String `tfsdk:"memory"`
	Disk              types.String `tfsdk:"disk"`
	ReadonlyDisk      types.Bool   `tfsdk:"readonly_disk"`
	Running           types.Bool   `tfsdk:"running"`
	Scheduling        types.Object `tfsdk:"scheduling"`
	Container         types.Object `tfsdk:"container"`
	MicroVM           types.Object `tfsdk:"microvm"`
	VM                types.Object `tfsdk:"vm"`
	Networks          types.List   `tfsdk:"network"`
	Volumes           types.Set    `tfsdk:"volume"`
	Status            types.String `tfsdk:"status"`
	ReservationStatus types.String `tfsdk:"reservation_status"`
	ReservationError  types.String `tfsdk:"reservation_error"`
}

type InstanceSchedulingModel struct {
	NodePool types.String `tfsdk:"node_pool"`
	Group    types.String `tfsdk:"group"`
}

func (InstanceSchedulingModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"node_pool": types.StringType,
		"group":     types.StringType,
	}
}

type InstanceContainerModel struct {
	Process types.Object `tfsdk:"process"`
}

func (InstanceContainerModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"process": types.ObjectType{AttrTypes: InstanceProcessModel{}.AttributeTypes()},
	}
}

type InstanceMicroVMModel struct {
	Kernel    types.String `tfsdk:"kernel"`
	CloudInit types.Object `tfsdk:"cloud_init"`
}

func (InstanceMicroVMModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"kernel":     types.StringType,
		"cloud_init": types.ObjectType{AttrTypes: InstanceCloudInitModel{}.AttributeTypes()},
	}
}

type InstanceVMModel struct {
	CloudInit types.Object `tfsdk:"cloud_init"`
}

func (InstanceVMModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"cloud_init": types.ObjectType{AttrTypes: InstanceCloudInitModel{}.AttributeTypes()},
	}
}

type InstanceCloudInitModel struct {
	User    types.String `tfsdk:"user"`
	Meta    types.String `tfsdk:"meta"`
	Vendor  types.String `tfsdk:"vendor"`
	Network types.String `tfsdk:"network"`
}

func (InstanceCloudInitModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"user":    types.StringType,
		"meta":    types.StringType,
		"vendor":  types.StringType,
		"network": types.StringType,
	}
}

type InstanceProcessModel struct {
	Args            types.List   `tfsdk:"args"`
	Cwd             types.String `tfsdk:"cwd"`
	Env             types.Map    `tfsdk:"env"`
	Terminal        types.Bool   `tfsdk:"terminal"`
	NoNewPrivileges types.Bool   `tfsdk:"no_new_privileges"`
}

func (InstanceProcessModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"args":              types.ListType{ElemType: types.StringType},
		"cwd":               types.StringType,
		"env":               types.MapType{ElemType: types.StringType},
		"terminal":          types.BoolType,
		"no_new_privileges": types.BoolType,
	}
}

type InstanceNetworkModel struct {
	NetworkID  types.String `tfsdk:"network_id"`
	MacAddress types.String `tfsdk:"mac_address"`
	Addresses  types.List   `tfsdk:"addresses"`
	Aliases    types.List   `tfsdk:"aliases"`
}

func (InstanceNetworkModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"network_id":  types.StringType,
		"mac_address": types.StringType,
		"addresses":   types.ListType{ElemType: types.StringType},
		"aliases":     types.ListType{ElemType: types.StringType},
	}
}

const (
	instanceStatusCreating = "creating"
	instanceStatusStopped  = "stopped"
	instanceStatusRunning  = "running"
)

const (
	reservationStatusPending    = "pending"
	reservationStatusConfirmed  = "confirmed"
	reservationStatusDispatched = "dispatched"
	reservationStatusPlaced     = "placed"
	reservationStatusFailed     = "failed"
)

const (
	instanceDefaultTimeout = 10 * time.Minute
	readBackTimeout        = 30 * time.Second
)

func (r *InstanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

func (r *InstanceResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A beanstack instance. Only running and the volumes of a vm or microvm change in place; beanstack cannot modify an instance yet, so every other change forces a replacement. Create waits until the instance is placed on a node, and with running = true until it runs; destroy stops it if needed and waits until it is gone.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The ID of the instance.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the instance, also its hostname.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"image": schema.StringAttribute{
				Required:    true,
				Description: "The image the instance boots from, by name or sha256.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"arch": schema.StringAttribute{
				Required:    true,
				Description: "The architecture of the instance, such as x86_64.",
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"cpu_cores": schema.Int32Attribute{
				Required:    true,
				Description: "The number of cpu cores.",
				Validators: []validator.Int32{
					int32validator.AtLeast(1),
				},
				PlanModifiers: []planmodifier.Int32{
					int32planmodifier.RequiresReplace(),
				},
			},
			"memory": schema.StringAttribute{
				Required:    true,
				Description: "The memory of the instance, such as 512Mi. Respelling the same number of bytes updates in place; any other change forces a replacement.",
				Validators: []validator.String{
					validators.ByteSize(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(sizeBytesDiffer, "a different number of bytes forces a replacement", "a different number of bytes forces a replacement"),
				},
			},
			"disk": schema.StringAttribute{
				Required:    true,
				Description: "The size of the root disk, such as 1Gi. Respelling the same number of bytes updates in place; any other change forces a replacement.",
				Validators: []validator.String{
					validators.ByteSize(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(sizeBytesDiffer, "a different number of bytes forces a replacement", "a different number of bytes forces a replacement"),
				},
			},
			"readonly_disk": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Mount the root disk read-only.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.RequiresReplace(),
				},
			},
			"running": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the instance should be running. Changes in place: flipping it starts or stops the instance. Reflects the requested power state, not the observed one; see status for that.",
			},
			"allow_stopping_for_update": schema.BoolAttribute{
				Optional:    true,
				Description: "Allow an update to stop a running instance and start it again. Changing the volumes of a running vm or microvm needs it.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The observed power state: creating until the node first reports, then stopped or running.",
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
		Blocks: map[string]schema.Block{
			"scheduling": schema.SingleNestedBlock{
				Description: "Where the instance may be placed.",
				Attributes: map[string]schema.Attribute{
					"node_pool": schema.StringAttribute{
						Optional:    true,
						Description: "The node pool to place the instance in.",
					},
					"group": schema.StringAttribute{
						Optional:    true,
						Description: "The scheduling group of the instance.",
					},
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"container": schema.SingleNestedBlock{
				Description: "Run the instance as a container. Exactly one of container, microvm or vm must be set. A stopped container cannot be started again (a known beanstack bug), so running = false is one-way for containers.",
				Blocks: map[string]schema.Block{
					"process": schema.SingleNestedBlock{
						Description: "The process to run. Anything left out falls back to the image's own configuration.",
						Attributes: map[string]schema.Attribute{
							"args": schema.ListAttribute{
								Optional:    true,
								ElementType: types.StringType,
								Description: "The command and its arguments.",
								Validators: []validator.List{
									listvalidator.SizeAtLeast(1),
								},
							},
							"cwd": schema.StringAttribute{
								Optional:    true,
								Description: "The working directory.",
							},
							"env": schema.MapAttribute{
								Optional:    true,
								ElementType: types.StringType,
								Description: "Environment variables, laid over the image's own.",
							},
							"terminal": schema.BoolAttribute{
								Optional:    true,
								Description: "Attach a terminal to the process.",
							},
							"no_new_privileges": schema.BoolAttribute{
								Optional:    true,
								Description: "Keep the process from gaining privileges.",
							},
						},
					},
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"microvm": schema.SingleNestedBlock{
				Description: "Run the instance as a cloud-hypervisor microvm, booting the kernel directly. Exactly one of container, microvm or vm must be set.",
				Attributes: map[string]schema.Attribute{
					"kernel": schema.StringAttribute{
						Optional:    true,
						Description: "The kernel image, by name or sha256. Required.",
						Validators: []validator.String{
							stringvalidator.LengthAtLeast(1),
						},
					},
				},
				Blocks: map[string]schema.Block{
					"cloud_init": cloudInitBlock(),
				},
				Validators: []validator.Object{
					objectvalidator.AlsoRequires(path.MatchRelative().AtName("kernel")),
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"vm": schema.SingleNestedBlock{
				Description: "Run the instance as a qemu virtual machine booting its image's own bootloader. Exactly one of container, microvm or vm must be set. A vm without cloud_init never configures its network.",
				Blocks: map[string]schema.Block{
					"cloud_init": cloudInitBlock(),
				},
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
			},
			"network": schema.ListNestedBlock{
				Description: "The networks the instance attaches to, in order: the first is eth0.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"network_id": schema.StringAttribute{
							Required:    true,
							Description: "The ID of the network.",
							Validators: []validator.String{
								validators.UUID(),
							},
						},
						"mac_address": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Description: "The MAC address of the adapter. Defaults to a random locally administered address.",
							Validators: []validator.String{
								validators.MacAddress(),
							},
							PlanModifiers: []planmodifier.String{
								stringplanmodifier.UseStateForUnknown(),
							},
						},
						"addresses": schema.ListAttribute{
							Optional:    true,
							Computed:    true,
							ElementType: types.StringType,
							Validators: []validator.List{
								listvalidator.SizeAtLeast(1),
							},
							Description: "The IP addresses of the adapter. Required on a manual ipam network, allocated on an auto one, never set on an unmanaged one.",
							PlanModifiers: []planmodifier.List{
								listplanmodifier.UseStateForUnknown(),
							},
						},
						"aliases": schema.ListAttribute{
							Optional:    true,
							ElementType: types.StringType,
							Validators: []validator.List{
								listvalidator.SizeAtLeast(1),
							},
							Description: "Extra dns names the instance answers to on this network. Shared aliases answer with every holder.",
						},
					},
				},
				PlanModifiers: []planmodifier.List{
					listplanmodifier.RequiresReplace(),
				},
			},
			"volume": instanceVolumeBlock(),
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create: true,
				Update: true,
				Delete: true,
			}),
		},
	}
}

func cloudInitBlock() schema.SingleNestedBlock {
	return schema.SingleNestedBlock{
		Description: "The cloud-init seed the guest is provisioned from.",
		Attributes: map[string]schema.Attribute{
			"user": schema.StringAttribute{
				Optional:    true,
				Description: "user-data.",
			},
			"meta": schema.StringAttribute{
				Optional:    true,
				Description: "meta-data, a YAML mapping.",
			},
			"vendor": schema.StringAttribute{
				Optional:    true,
				Description: "vendor-data.",
			},
			"network": schema.StringAttribute{
				Optional:    true,
				Description: "network-config (netplan v2).",
			},
		},
	}
}

func (r *InstanceResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("container"),
			path.MatchRoot("microvm"),
			path.MatchRoot("vm"),
		),
	}
}

func (r *InstanceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func instanceStatusFromProto(status beanstackTypes.InstanceStatus) (string, error) {
	switch status {
	case beanstackTypes.InstanceStatus_INSTANCE_STATUS_CREATING:
		return instanceStatusCreating, nil
	case beanstackTypes.InstanceStatus_INSTANCE_STATUS_STOPPED:
		return instanceStatusStopped, nil
	case beanstackTypes.InstanceStatus_INSTANCE_STATUS_RUNNING:
		return instanceStatusRunning, nil
	default:
		return "", fmt.Errorf("unknown instance status: %s", status)
	}
}

func desiredRunningFromProto(status beanstackTypes.InstanceStatus) (bool, error) {
	switch status {
	case beanstackTypes.InstanceStatus_INSTANCE_STATUS_RUNNING:
		return true, nil
	case beanstackTypes.InstanceStatus_INSTANCE_STATUS_STOPPED:
		return false, nil
	default:
		return false, fmt.Errorf("unknown desired instance status: %s", status)
	}
}

func reservationStatusFromProto(status northbound.ReservationStatus) (string, error) {
	switch status {
	case northbound.ReservationStatus_RESERVATION_STATUS_PENDING:
		return reservationStatusPending, nil
	case northbound.ReservationStatus_RESERVATION_STATUS_CONFIRMED:
		return reservationStatusConfirmed, nil
	case northbound.ReservationStatus_RESERVATION_STATUS_DISPATCHED:
		return reservationStatusDispatched, nil
	case northbound.ReservationStatus_RESERVATION_STATUS_PLACED:
		return reservationStatusPlaced, nil
	case northbound.ReservationStatus_RESERVATION_STATUS_FAILED:
		return reservationStatusFailed, nil
	default:
		return "", fmt.Errorf("unknown reservation status: %s", status)
	}
}

type instanceKind interface {
	request(ctx context.Context) (*northbound.CreateInstanceRequest, error)
}

type containerKind struct {
	object types.Object
}

func (k containerKind) request(ctx context.Context) (*northbound.CreateInstanceRequest, error) {
	var container InstanceContainerModel

	diags := k.object.As(ctx, &container, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, fmt.Errorf("reading container configuration: %v", diags.Errors())
	}

	details := &northbound.ContainerDetails{}

	if !container.Process.IsNull() {
		process, err := containerProcessRequest(ctx, container.Process)
		if err != nil {
			return nil, err
		}

		details.Process = process
	}

	return &northbound.CreateInstanceRequest{
		Details: &northbound.CreateInstanceRequest_ContainerDetails{ContainerDetails: details},
	}, nil
}

type microVMKind struct {
	object types.Object
}

func (k microVMKind) request(ctx context.Context) (*northbound.CreateInstanceRequest, error) {
	var microVM InstanceMicroVMModel

	diags := k.object.As(ctx, &microVM, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, fmt.Errorf("reading microvm configuration: %v", diags.Errors())
	}

	details := &northbound.MicroVmDetails{
		Kernel: microVM.Kernel.ValueString(),
	}

	cloudInit, err := cloudInitRequest(ctx, microVM.CloudInit)
	if err != nil {
		return nil, err
	}

	details.CloudInit = cloudInit

	return &northbound.CreateInstanceRequest{
		Details: &northbound.CreateInstanceRequest_MicroVmDetails{MicroVmDetails: details},
	}, nil
}

type vmKind struct {
	object types.Object
}

func (k vmKind) request(ctx context.Context) (*northbound.CreateInstanceRequest, error) {
	var vm InstanceVMModel

	diags := k.object.As(ctx, &vm, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, fmt.Errorf("reading vm configuration: %v", diags.Errors())
	}

	cloudInit, err := cloudInitRequest(ctx, vm.CloudInit)
	if err != nil {
		return nil, err
	}

	return &northbound.CreateInstanceRequest{
		Details: &northbound.CreateInstanceRequest_VmDetails{VmDetails: &northbound.VmDetails{CloudInit: cloudInit}},
	}, nil
}

func cloudInitRequest(ctx context.Context, object types.Object) (*beanstackTypes.CloudInitData, error) {
	if object.IsNull() {
		return nil, nil
	}

	var cloudInit InstanceCloudInitModel

	diags := object.As(ctx, &cloudInit, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, fmt.Errorf("reading cloud-init configuration: %v", diags.Errors())
	}

	return &beanstackTypes.CloudInitData{
		User:    cloudInit.User.ValueString(),
		Meta:    cloudInit.Meta.ValueString(),
		Vendor:  cloudInit.Vendor.ValueString(),
		Network: cloudInit.Network.ValueString(),
	}, nil
}

func containerProcessRequest(ctx context.Context, object types.Object) (*beanstackTypes.ContainerProcess, error) {
	var process InstanceProcessModel

	diags := object.As(ctx, &process, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, fmt.Errorf("reading process configuration: %v", diags.Errors())
	}

	result := &beanstackTypes.ContainerProcess{
		Cwd: process.Cwd.ValueString(),
	}

	if !process.Args.IsNull() {
		diags = process.Args.ElementsAs(ctx, &result.Args, false)
		if diags.HasError() {
			return nil, fmt.Errorf("reading process args: %v", diags.Errors())
		}
	}

	if !process.Env.IsNull() {
		diags = process.Env.ElementsAs(ctx, &result.Env, false)
		if diags.HasError() {
			return nil, fmt.Errorf("reading process env: %v", diags.Errors())
		}
	}

	if !process.Terminal.IsNull() {
		result.Terminal = &beanstackTypes.NullableBool{Value: process.Terminal.ValueBool()}
	}

	if !process.NoNewPrivileges.IsNull() {
		result.NoNewPrivileges = &beanstackTypes.NullableBool{Value: process.NoNewPrivileges.ValueBool()}
	}

	return result, nil
}

func getInstanceKind(plan *InstanceResourceModel) (instanceKind, error) {
	switch {
	case !plan.Container.IsNull():
		return containerKind{object: plan.Container}, nil
	case !plan.MicroVM.IsNull():
		return microVMKind{object: plan.MicroVM}, nil
	case !plan.VM.IsNull():
		return vmKind{object: plan.VM}, nil
	default:
		return nil, errors.New("exactly one instance kind must be set")
	}
}

func randomMacAddress(rnd random.Service) string {
	mac := net.HardwareAddr(rnd.Bytes(6))

	mac[0] = (mac[0] &^ 0b1) | 0b10

	return mac.String()
}

func instanceNetworkRequests(ctx context.Context, rnd random.Service, networks types.List) ([]*northbound.NetworkInfo, error) {
	if networks.IsNull() {
		return nil, nil
	}

	var models []InstanceNetworkModel

	diags := networks.ElementsAs(ctx, &models, false)
	if diags.HasError() {
		return nil, fmt.Errorf("reading networks: %v", diags.Errors())
	}

	var requests []*northbound.NetworkInfo

	for _, model := range models {
		request := &northbound.NetworkInfo{
			Id: model.NetworkID.ValueString(),
		}

		if model.MacAddress.IsNull() || model.MacAddress.IsUnknown() {
			request.MacAddress = randomMacAddress(rnd)
		} else {
			request.MacAddress = model.MacAddress.ValueString()
		}

		if !model.Addresses.IsNull() && !model.Addresses.IsUnknown() {
			diags = model.Addresses.ElementsAs(ctx, &request.Addresses, false)
			if diags.HasError() {
				return nil, fmt.Errorf("reading network addresses: %v", diags.Errors())
			}
		}

		if !model.Aliases.IsNull() {
			diags = model.Aliases.ElementsAs(ctx, &request.Aliases, false)
			if diags.HasError() {
				return nil, fmt.Errorf("reading network aliases: %v", diags.Errors())
			}
		}

		requests = append(requests, request)
	}

	return requests, nil
}

func findInstance(ctx context.Context, client *beanstack.Client, identifier string) (*northbound.InspectInstanceResponse, error) {
	item, err := client.InstanceService().InspectInstance(ctx, connect.NewRequest(&northbound.InspectInstanceRequest{
		Identifier: identifier,
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("inspecting instance: %w", err)
	}

	return item.Msg, nil
}

func imageSha256(ctx context.Context, client *beanstack.Client, identifier string) (string, error) {
	images, err := client.ImagesService().ListImages(ctx, connect.NewRequest(&northbound.ListImagesRequest{}))
	if err != nil {
		return "", fmt.Errorf("listing images: %w", err)
	}

	for _, image := range images.Msg.GetImages() {
		if image.GetName() == identifier || image.GetSha256() == identifier {
			return image.GetSha256(), nil
		}
	}

	return "", nil
}

func (r *InstanceResource) applyResponse(ctx context.Context, model *InstanceResourceModel, item *northbound.InspectInstanceResponse) []error {
	model.ID = types.StringValue(item.GetId())
	model.Name = types.StringValue(item.GetName())

	priorImage := model.Image
	priorMicroVM := model.MicroVM
	priorVM := model.VM
	priorMemory := model.Memory
	priorDisk := model.Disk
	priorScheduling := model.Scheduling

	errs := model.apply(ctx, item)

	keepSizeSpelling(&model.Memory, priorMemory, item.GetMachineSpec().GetRamBytes())
	keepSizeSpelling(&model.Disk, priorDisk, item.GetMachineSpec().GetDiskBytes())

	if priorScheduling.IsNull() && item.GetSchedulingInfo().GetNodePool() == "" && item.GetSchedulingInfo().GetGroup() == "" {
		model.Scheduling = types.ObjectNull(InstanceSchedulingModel{}.AttributeTypes())
	}

	image, err := keepImageSpelling(ctx, r.client, priorImage, model.Image)
	if err != nil {
		errs = append(errs, err)
		return errs
	}

	model.Image = image

	if !priorMicroVM.IsNull() && !priorMicroVM.IsUnknown() && !model.MicroVM.IsNull() {
		microVM, microVMErrs := r.keepMicroVMSpelling(ctx, priorMicroVM, model.MicroVM)
		errs = append(errs, microVMErrs...)
		model.MicroVM = microVM
	}

	if !priorVM.IsNull() && !priorVM.IsUnknown() && !model.VM.IsNull() {
		vm, vmErrs := keepVMSpelling(ctx, priorVM, model.VM)
		errs = append(errs, vmErrs...)
		model.VM = vm
	}

	return errs
}

func keepVMSpelling(ctx context.Context, priorObject types.Object, reportedObject types.Object) (types.Object, []error) {
	var prior InstanceVMModel

	diags := priorObject.As(ctx, &prior, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return reportedObject, diagErrors(diags.Errors())
	}

	var reported InstanceVMModel

	diags = reportedObject.As(ctx, &reported, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return reportedObject, diagErrors(diags.Errors())
	}

	if !reported.CloudInit.IsNull() || prior.CloudInit.IsNull() {
		return reportedObject, nil
	}

	cloudInit, errs := emptyCloudInitObject()
	if len(errs) > 0 {
		return reportedObject, errs
	}

	object, diags := types.ObjectValue(InstanceVMModel{}.AttributeTypes(), map[string]attr.Value{
		"cloud_init": cloudInit,
	})

	return object, diagErrors(diags.Errors())
}

func keepImageSpelling(ctx context.Context, client *beanstack.Client, prior types.String, reported types.String) (types.String, error) {
	if prior.IsNull() || prior.IsUnknown() || prior.Equal(reported) {
		return reported, nil
	}

	priorSha, err := imageSha256(ctx, client, prior.ValueString())
	if err != nil {
		return reported, err
	}

	reportedSha, err := imageSha256(ctx, client, reported.ValueString())
	if err != nil {
		return reported, err
	}

	if priorSha != "" && priorSha == reportedSha {
		return prior, nil
	}

	return reported, nil
}

func (r *InstanceResource) keepMicroVMSpelling(ctx context.Context, priorObject types.Object, reportedObject types.Object) (types.Object, []error) {
	var prior InstanceMicroVMModel

	diags := priorObject.As(ctx, &prior, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return reportedObject, diagErrors(diags.Errors())
	}

	var reported InstanceMicroVMModel

	diags = reportedObject.As(ctx, &reported, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return reportedObject, diagErrors(diags.Errors())
	}

	kernel, err := keepImageSpelling(ctx, r.client, prior.Kernel, reported.Kernel)
	if err != nil {
		return reportedObject, []error{err}
	}

	cloudInit := reported.CloudInit
	if cloudInit.IsNull() && !prior.CloudInit.IsNull() {
		emptyCloudInit, emptyErrs := emptyCloudInitObject()
		if len(emptyErrs) > 0 {
			return reportedObject, emptyErrs
		}

		cloudInit = emptyCloudInit
	}

	object, diags := types.ObjectValue(InstanceMicroVMModel{}.AttributeTypes(), map[string]attr.Value{
		"kernel":     kernel,
		"cloud_init": cloudInit,
	})

	return object, diagErrors(diags.Errors())
}

func keepSizeSpelling(target *types.String, prior types.String, sizeBytes uint64) {
	if prior.IsNull() || prior.IsUnknown() {
		return
	}

	priorBytes, err := humanize.ParseBytes(prior.ValueString())
	if err == nil && priorBytes == sizeBytes {
		*target = prior
	}
}

func stringListOrNull(ctx context.Context, values []string) (types.List, []error) {
	if len(values) == 0 {
		return types.ListNull(types.StringType), nil
	}

	list, diags := types.ListValueFrom(ctx, types.StringType, values)

	return list, diagErrors(diags.Errors())
}

func diagErrors(diagnostics []diag.Diagnostic) []error {
	var errs []error
	for _, diagnostic := range diagnostics {
		errs = append(errs, fmt.Errorf("%s: %s", diagnostic.Summary(), diagnostic.Detail()))
	}

	return errs
}

func optionalBool(value *beanstackTypes.NullableBool) types.Bool {
	if value == nil {
		return types.BoolNull()
	}

	return types.BoolValue(value.GetValue())
}

func containerObject(ctx context.Context, details *northbound.ContainerDetails) (types.Object, []error) {
	var errs []error

	processObject := types.ObjectNull(InstanceProcessModel{}.AttributeTypes())

	process := details.GetProcess()
	if process != nil {
		args, argErrs := stringListOrNull(ctx, process.GetArgs())
		errs = append(errs, argErrs...)

		env := types.MapNull(types.StringType)
		if len(process.GetEnv()) > 0 {
			envValue, diags := types.MapValueFrom(ctx, types.StringType, process.GetEnv())
			errs = append(errs, diagErrors(diags.Errors())...)
			env = envValue
		}

		object, diags := types.ObjectValue(InstanceProcessModel{}.AttributeTypes(), map[string]attr.Value{
			"args":              args,
			"cwd":               optionalString(process.GetCwd()),
			"env":               env,
			"terminal":          optionalBool(process.GetTerminal()),
			"no_new_privileges": optionalBool(process.GetNoNewPrivileges()),
		})
		errs = append(errs, diagErrors(diags.Errors())...)
		processObject = object
	}

	object, diags := types.ObjectValue(InstanceContainerModel{}.AttributeTypes(), map[string]attr.Value{
		"process": processObject,
	})
	errs = append(errs, diagErrors(diags.Errors())...)

	return object, errs
}

func cloudInitObject(cloudInit *beanstackTypes.CloudInitData) (types.Object, []error) {
	if cloudInit.GetUser() == "" && cloudInit.GetMeta() == "" && cloudInit.GetVendor() == "" && cloudInit.GetNetwork() == "" {
		return types.ObjectNull(InstanceCloudInitModel{}.AttributeTypes()), nil
	}

	object, diags := types.ObjectValue(InstanceCloudInitModel{}.AttributeTypes(), map[string]attr.Value{
		"user":    optionalString(cloudInit.GetUser()),
		"meta":    optionalString(cloudInit.GetMeta()),
		"vendor":  optionalString(cloudInit.GetVendor()),
		"network": optionalString(cloudInit.GetNetwork()),
	})

	return object, diagErrors(diags.Errors())
}

func emptyCloudInitObject() (types.Object, []error) {
	object, diags := types.ObjectValue(InstanceCloudInitModel{}.AttributeTypes(), map[string]attr.Value{
		"user":    types.StringNull(),
		"meta":    types.StringNull(),
		"vendor":  types.StringNull(),
		"network": types.StringNull(),
	})

	return object, diagErrors(diags.Errors())
}

func vmObject(details *northbound.VmDetails) (types.Object, []error) {
	cloudInit, errs := cloudInitObject(details.GetCloudInit())

	object, diags := types.ObjectValue(InstanceVMModel{}.AttributeTypes(), map[string]attr.Value{
		"cloud_init": cloudInit,
	})
	errs = append(errs, diagErrors(diags.Errors())...)

	return object, errs
}

func microVMObject(details *northbound.MicroVmDetails) (types.Object, []error) {
	cloudInit, errs := cloudInitObject(details.GetCloudInit())

	object, diags := types.ObjectValue(InstanceMicroVMModel{}.AttributeTypes(), map[string]attr.Value{
		"kernel":     types.StringValue(details.GetKernel()),
		"cloud_init": cloudInit,
	})
	errs = append(errs, diagErrors(diags.Errors())...)

	return object, errs
}

func networksList(ctx context.Context, networks []*northbound.NetworkInfo) (types.List, []error) {
	var (
		errs   []error
		values []attr.Value
	)

	for _, network := range networks {
		addresses, addressErrs := types.ListValueFrom(ctx, types.StringType, network.GetAddresses())
		errs = append(errs, diagErrors(addressErrs.Errors())...)

		aliases, aliasErrs := stringListOrNull(ctx, network.GetAliases())
		errs = append(errs, aliasErrs...)

		object, diags := types.ObjectValue(InstanceNetworkModel{}.AttributeTypes(), map[string]attr.Value{
			"network_id":  types.StringValue(network.GetId()),
			"mac_address": types.StringValue(network.GetMacAddress()),
			"addresses":   addresses,
			"aliases":     aliases,
		})
		errs = append(errs, diagErrors(diags.Errors())...)
		values = append(values, object)
	}

	elementType := types.ObjectType{AttrTypes: InstanceNetworkModel{}.AttributeTypes()}

	if len(values) == 0 {
		return types.ListNull(elementType), errs
	}

	list, diags := types.ListValue(elementType, values)
	errs = append(errs, diagErrors(diags.Errors())...)

	return list, errs
}

func (model *InstanceAttributesModel) apply(ctx context.Context, item *northbound.InspectInstanceResponse) []error {
	var errs []error

	model.Image = types.StringValue(item.GetImage())
	model.Arch = types.StringValue(item.GetArch())
	model.CPUCores = types.Int32Value(int32(item.GetMachineSpec().GetCpuCores())) //nolint:gosec // Core counts the provider created fit cpu_cores' int32.
	model.Memory = types.StringValue(formatSize(item.GetMachineSpec().GetRamBytes()))
	model.Disk = types.StringValue(formatSize(item.GetMachineSpec().GetDiskBytes()))
	model.ReadonlyDisk = types.BoolValue(item.GetReadonlyDisk())
	model.ReservationError = optionalString(item.GetReservationError())

	scheduling, diags := types.ObjectValue(InstanceSchedulingModel{}.AttributeTypes(), map[string]attr.Value{
		"node_pool": optionalString(item.GetSchedulingInfo().GetNodePool()),
		"group":     optionalString(item.GetSchedulingInfo().GetGroup()),
	})
	errs = append(errs, diagErrors(diags.Errors())...)
	model.Scheduling = scheduling

	model.Container = types.ObjectNull(InstanceContainerModel{}.AttributeTypes())
	model.MicroVM = types.ObjectNull(InstanceMicroVMModel{}.AttributeTypes())
	model.VM = types.ObjectNull(InstanceVMModel{}.AttributeTypes())

	switch details := item.GetDetails().(type) {
	case *northbound.InspectInstanceResponse_ContainerDetails:
		container, containerErrs := containerObject(ctx, details.ContainerDetails)
		errs = append(errs, containerErrs...)
		model.Container = container

	case *northbound.InspectInstanceResponse_VmDetails:
		vm, vmErrs := vmObject(details.VmDetails)
		errs = append(errs, vmErrs...)
		model.VM = vm

	case *northbound.InspectInstanceResponse_MicroVmDetails:
		microVM, microVMErrs := microVMObject(details.MicroVmDetails)
		errs = append(errs, microVMErrs...)
		model.MicroVM = microVM

	default:
		errs = append(errs, fmt.Errorf("unknown instance kind: %T", item.GetDetails()))
	}

	networks, networkErrs := networksList(ctx, item.GetNetworks())
	errs = append(errs, networkErrs...)
	model.Networks = networks

	volumes, volumeErrs := volumesSet(item.GetVolumes())
	errs = append(errs, volumeErrs...)
	model.Volumes = volumes

	instanceStatus, err := instanceStatusFromProto(item.GetStatus())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Status = types.StringValue(instanceStatus)
	}

	running, err := desiredRunningFromProto(item.GetDesiredStatus())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.Running = types.BoolValue(running)
	}

	reservationStatus, err := reservationStatusFromProto(item.GetReservationStatus())
	if err != nil {
		errs = append(errs, err)
	} else {
		model.ReservationStatus = types.StringValue(reservationStatus)
	}

	return errs
}

func instanceWaitError(ctx context.Context, id string, goal string, last *northbound.InspectInstanceResponse, err error) error {
	if ctx.Err() == nil {
		return fmt.Errorf("waiting for instance %s to %s: %w", id, goal, err)
	}

	if last == nil {
		return fmt.Errorf("timed out waiting for instance %s to %s", id, goal)
	}

	lastReservation, reservationErr := reservationStatusFromProto(last.GetReservationStatus())
	if reservationErr != nil {
		return fmt.Errorf("timed out waiting for instance %s to %s: %w", id, goal, reservationErr)
	}

	lastStatus, statusErr := instanceStatusFromProto(last.GetStatus())
	if statusErr != nil {
		return fmt.Errorf("timed out waiting for instance %s to %s: %w", id, goal, statusErr)
	}

	return fmt.Errorf("timed out waiting for instance %s to %s (reservation: %s, status: %s)", id, goal, lastReservation, lastStatus)
}

func (r *InstanceResource) waitForPlaced(ctx context.Context, id string) (*northbound.InspectInstanceResponse, error) {
	var last *northbound.InspectInstanceResponse

	err := poll(ctx, func(ctx context.Context) (bool, error) {
		item, err := findInstance(ctx, r.client, id)
		if err != nil {
			return false, err
		}

		if item == nil {
			return false, errors.New("the instance no longer exists")
		}

		last = item

		switch item.GetReservationStatus() {
		case northbound.ReservationStatus_RESERVATION_STATUS_PLACED:
			return true, nil
		case northbound.ReservationStatus_RESERVATION_STATUS_FAILED:
			return false, fmt.Errorf("creation failed: %s", item.GetReservationError())
		case northbound.ReservationStatus_RESERVATION_STATUS_PENDING, northbound.ReservationStatus_RESERVATION_STATUS_CONFIRMED, northbound.ReservationStatus_RESERVATION_STATUS_DISPATCHED:
			return false, nil
		default:
			return false, fmt.Errorf("unknown reservation status: %s", item.GetReservationStatus())
		}
	})
	if err != nil {
		return last, instanceWaitError(ctx, id, "be placed", last, err)
	}

	return last, nil
}

func (r *InstanceResource) waitForStatus(ctx context.Context, id string, want beanstackTypes.InstanceStatus) (*northbound.InspectInstanceResponse, error) {
	var last *northbound.InspectInstanceResponse

	goal, err := instanceStatusFromProto(want)
	if err != nil {
		return nil, err
	}

	err = poll(ctx, func(ctx context.Context) (bool, error) {
		item, err := findInstance(ctx, r.client, id)
		if err != nil {
			return false, err
		}

		if item == nil {
			return false, errors.New("the instance no longer exists")
		}

		last = item

		return item.GetStatus() == want, nil
	})
	if err != nil {
		return last, instanceWaitError(ctx, id, "be "+goal, last, err)
	}

	return last, nil
}

func (r *InstanceResource) waitForGone(ctx context.Context, id string) error {
	var last *northbound.InspectInstanceResponse

	err := poll(ctx, func(ctx context.Context) (bool, error) {
		item, err := findInstance(ctx, r.client, id)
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
		return instanceWaitError(ctx, id, "be deleted", last, err)
	}

	return nil
}

func (r *InstanceResource) setFromResponse(ctx context.Context, model *InstanceResourceModel, item *northbound.InspectInstanceResponse, state *tfsdk.State, diagnostics *diag.Diagnostics) {
	applyErrs := r.applyResponse(ctx, model, item)
	for _, applyErr := range applyErrs {
		diagnostics.AddError("failed to map instance response", applyErr.Error())
	}

	if diagnostics.HasError() {
		return
	}

	diags := state.Set(ctx, model)
	diagnostics.Append(diags...)
}

func (r *InstanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan InstanceResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout, diags := plan.Timeouts.Create(ctx, instanceDefaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	kind, err := getInstanceKind(&plan)
	if err != nil {
		resp.Diagnostics.AddError("invalid instance configuration", err.Error())
		return
	}

	createRequest, err := kind.request(ctx)
	if err != nil {
		resp.Diagnostics.AddError("invalid instance configuration", err.Error())
		return
	}

	ramBytes, err := humanize.ParseBytes(plan.Memory.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid memory", err.Error())
		return
	}

	diskBytes, err := humanize.ParseBytes(plan.Disk.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid disk", err.Error())
		return
	}

	networks, err := instanceNetworkRequests(ctx, r.random, plan.Networks)
	if err != nil {
		resp.Diagnostics.AddError("invalid network configuration", err.Error())
		return
	}

	schedulingInfo := &beanstackTypes.SchedulingInfo{}

	if !plan.Scheduling.IsNull() {
		var scheduling InstanceSchedulingModel

		diags = plan.Scheduling.As(ctx, &scheduling, basetypes.ObjectAsOptions{})
		resp.Diagnostics.Append(diags...)

		if resp.Diagnostics.HasError() {
			return
		}

		schedulingInfo.NodePool = scheduling.NodePool.ValueString()
		schedulingInfo.Group = scheduling.Group.ValueString()
	}

	createRequest.Name = plan.Name.ValueString()
	createRequest.Image = plan.Image.ValueString()
	createRequest.Arch = plan.Arch.ValueString()
	createRequest.MachineSpec = &beanstackTypes.MachineSpec{
		CpuCores:  uint32(plan.CPUCores.ValueInt32()), //nolint:gosec // The schema validates cpu_cores as at least 1.
		RamBytes:  ramBytes,
		DiskBytes: diskBytes,
	}
	createRequest.ReadonlyDisk = plan.ReadonlyDisk.ValueBool()
	createRequest.SchedulingInfo = schedulingInfo
	createRequest.Networks = networks
	volumes, diags := instanceVolumesOf(ctx, plan.Volumes)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	wantRunning := plan.Running.ValueBool()
	createRequest.StartImmediately = wantRunning && len(volumes) == 0

	createResponse, err := r.client.InstanceService().CreateInstance(ctx, connect.NewRequest(createRequest))
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to create instance", err)
		return
	}

	item, err := findInstance(ctx, r.client, createResponse.Msg.GetId())
	if err != nil {
		resp.Diagnostics.AddError("failed to read back created instance", err.Error())
		return
	}

	if item == nil {
		resp.Diagnostics.AddError("failed to read back created instance", fmt.Sprintf("instance %s was created but the inspect endpoint does not know it", createResponse.Msg.GetId()))
		return
	}

	r.setFromResponse(ctx, &plan, item, &resp.State, &resp.Diagnostics)

	if resp.Diagnostics.HasError() {
		return
	}

	err = r.bringUp(ctx, createResponse.Msg.GetId(), volumes, wantRunning)
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "instance did not come up", err)
	}

	r.readBack(ctx, createResponse.Msg.GetId(), &plan, &resp.State, &resp.Diagnostics)
}

func (r *InstanceResource) bringUp(ctx context.Context, id string, volumes []instanceVolume, running bool) error {
	_, err := r.waitForPlaced(ctx, id)
	if err != nil {
		return err
	}

	if len(volumes) > 0 {
		err = attachVolumes(ctx, r.client, id, volumes)
		if err != nil {
			return err
		}

		if !running {
			return nil
		}

		return r.setRunning(ctx, id, true)
	}

	if !running {
		return nil
	}

	_, err = r.waitForStatus(ctx, id, beanstackTypes.InstanceStatus_INSTANCE_STATUS_RUNNING)

	return err
}

func (r *InstanceResource) readBack(ctx context.Context, id string, model *InstanceResourceModel, state *tfsdk.State, diagnostics *diag.Diagnostics) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readBackTimeout)
	defer cancel()

	item, err := findInstance(ctx, r.client, id)
	if err != nil {
		diagnostics.AddError("failed to read instance", err.Error())
		return
	}

	if item == nil {
		diagnostics.AddError("failed to read instance", fmt.Sprintf("instance %s no longer exists", id))
		return
	}

	applyErrs := r.applyResponse(ctx, model, item)
	for _, applyErr := range applyErrs {
		diagnostics.AddError("failed to map instance response", applyErr.Error())
	}

	if len(applyErrs) > 0 {
		return
	}

	diags := state.Set(ctx, model)
	diagnostics.Append(diags...)
}

func (r *InstanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state InstanceResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	item, err := findInstance(ctx, r.client, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("failed to read instance", err.Error())
		return
	}

	if item == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	r.setFromResponse(ctx, &state, item, &resp.State, &resp.Diagnostics)
}

func (r *InstanceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *InstanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan InstanceResourceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	var state InstanceResourceModel

	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout, diags := plan.Timeouts.Update(ctx, instanceDefaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	err := r.changeInPlace(ctx, plan, state)
	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to update instance", err)
	}

	r.readBack(ctx, state.ID.ValueString(), &plan, &resp.State, &resp.Diagnostics)
}

func (r *InstanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state InstanceResourceModel

	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout, diags := state.Timeouts.Delete(ctx, instanceDefaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	_, err := r.client.InstanceService().DeleteInstance(ctx, connect.NewRequest(&northbound.DeleteInstanceRequest{
		Identifier: state.ID.ValueString(),
		Force:      true,
	}))
	if connect.CodeOf(err) == connect.CodeNotFound {
		return
	}

	if err != nil {
		beanstack.AppendGrpcError(&resp.Diagnostics, "failed to delete instance", err)
		return
	}

	err = r.waitForGone(ctx, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("instance was not deleted", err.Error())
	}
}
