package resources

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	beanstack "provider/internal/client"
	"provider/validators"
	"strings"

	"github.com/dustin/go-humanize"
	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var _ resource.Resource = &InstanceResource{}
var _ resource.ResourceWithConfigure = &InstanceResource{}

func NewInstanceResource() resource.Resource {
	return &InstanceResource{}
}

type InstanceResource struct {
	client *beanstack.Client
}

type InstanceResourceModel struct {
	Id        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Type      types.String `tfsdk:"type"`
	Arch      types.String `tfsdk:"arch"`
	Resources types.Object `tfsdk:"resources"`
	Source    types.Object `tfsdk:"source"`
	Vm        types.Object `tfsdk:"vm"`
	Networks  types.List   `tfsdk:"network"`
	//Volumes   types.List   `tfsdk:"volume"`
}

type InstanceResourceResourcesModel struct {
	Cpu    types.Int32  `tfsdk:"cpu"`
	Memory types.String `tfsdk:"memory"`
	Disk   types.String `tfsdk:"disk"`
}

type InstanceResourceSourceModel struct {
	Url    types.String `tfsdk:"url"`
	Digest types.String `tfsdk:"digest"`
}

type InstanceResourceVmModel struct {
	CloudInit types.Object `tfsdk:"cloud_init"`
}

type InstanceResourceVmCloudInitModel struct {
	Metadata   types.String `tfsdk:"metadata"`
	Network    types.String `tfsdk:"network"`
	UserData   types.String `tfsdk:"user_data"`
	VendorData types.String `tfsdk:"vendor_data"`
}

type InstanceResourceNetworkModel struct {
	Id         types.String `tfsdk:"id"`
	MacAddress types.String `tfsdk:"mac_address"`
}

func (m InstanceResourceNetworkModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"id":          types.StringType,
		"mac_address": types.StringType,
	}
}

type InstanceResourceVolumeModel struct {
	Id types.String `tfsdk:"id"`
}

func (r *InstanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

func (r *InstanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Optional:    true,
				Description: "The ID of the instance.",
				Validators: []validator.String{
					validators.Uuid(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The name of the instance.",
			},
			"type": schema.StringAttribute{
				Required:    true,
				Description: "The type of the instance",
				Validators: []validator.String{
					stringvalidator.OneOfCaseInsensitive("vm", "container", "microvm"),
				},
			},
			"arch": schema.StringAttribute{
				Required:    true,
				Description: "The CPU architecture of the instance",
			},
			"resources": schema.SingleNestedAttribute{
				Required:    true,
				Description: "The resources of the instance",
				Attributes: map[string]schema.Attribute{
					"cpu": schema.Int32Attribute{
						Required:    true,
						Description: "The number of virtual CPU cores",
						Validators: []validator.Int32{
							int32validator.AtLeast(1),
						},
					},
					"memory": schema.StringAttribute{
						Required:    true,
						Description: "The amount of memory (RAM)",
						Validators: []validator.String{
							validators.ByteSize(),
						},
					},
					"disk": schema.StringAttribute{
						Required:    true,
						Description: "The size of the root disk",
						Validators: []validator.String{
							validators.ByteSize(),
						},
					},
				},
			},
			"source": schema.SingleNestedAttribute{
				Required:    true,
				Description: "The disk image source for the root disk",
				Attributes: map[string]schema.Attribute{
					"url": schema.StringAttribute{
						Required:    true,
						Description: "The url from which the disk image should be fetched",
					},
					"digest": schema.StringAttribute{
						Computed:    true,
						Optional:    true,
						Description: "The SHA256 hash of the disk image",
					},
				},
			},
			"vm": schema.SingleNestedAttribute{
				Optional:    true,
				Description: "VM-specific configuration",
				Attributes: map[string]schema.Attribute{
					"cloud_init": schema.SingleNestedAttribute{
						Optional:    true,
						Description: "Cloud-Init",
						Attributes: map[string]schema.Attribute{
							"metadata": schema.StringAttribute{
								Optional:    true,
								Description: "Cloud-init metadata",
							},
							"network": schema.StringAttribute{
								Optional:    true,
								Description: "Cloud-init network configuration",
							},
							"user_data": schema.StringAttribute{
								Optional:    true,
								Description: "Cloud-init user data",
							},
							"vendor_data": schema.StringAttribute{
								Optional:    true,
								Description: "Cloud-init vendor data",
							},
						},
					},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"network": schema.ListNestedBlock{
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Required:    true,
							Description: "Id of the network to connect",
							Validators: []validator.String{
								validators.Uuid(),
							},
						},
						"mac_address": schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Description: "MAC address of the network adapter",
							Validators: []validator.String{
								validators.MacAddress(),
							},
						},
					},
				},
				Description: "Attach a network to the instance",
			},
		},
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

func (r *InstanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var config InstanceResourceModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)

	var resources InstanceResourceResourcesModel
	diags = config.Resources.As(ctx, &resources, basetypes.ObjectAsOptions{})
	resp.Diagnostics.Append(diags...)

	var source InstanceResourceSourceModel
	diags = config.Source.As(ctx, &source, basetypes.ObjectAsOptions{})
	resp.Diagnostics.Append(diags...)

	var networks []InstanceResourceNetworkModel
	diags = config.Networks.ElementsAs(ctx, &networks, false)
	resp.Diagnostics.Append(diags...)

	//var volumes []InstanceResourceVolumeModel
	//diags = config.Volumes.ElementsAs(ctx, &volumes, false)
	//resp.Diagnostics.Append(diags...)

	createInstanceRequest := &northbound.CreateInstanceRequest{
		MachineSpec:      &beanstackTypes.MachineSpec{},
		ImageInfo:        &beanstackTypes.ImageInfo{},
		StartImmediately: true,
		Arch:             config.Arch.ValueString(),
	}

	createInstanceRequest.MachineSpec.CpuCores = uint32(resources.Cpu.ValueInt32())

	var err error
	createInstanceRequest.MachineSpec.RamBytes, err = humanize.ParseBytes(resources.Memory.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid memory size", err.Error())
	}

	createInstanceRequest.MachineSpec.DiskBytes, err = humanize.ParseBytes(resources.Disk.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("invalid disk size", err.Error())
	}

	createInstanceRequest.ImageInfo.Url = source.Url.ValueString()
	if !source.Digest.IsUnknown() {
		createInstanceRequest.ImageInfo.Digest = source.Digest.ValueString()
	}

	for _, network := range networks {
		ni := &northbound.NetworkInfo{}

		if !network.Id.IsUnknown() {
			ni.Id = network.Id.ValueString()
		}

		createInstanceRequest.Networks = append(createInstanceRequest.Networks, ni)
	}

	// TODO: volumes

	if strings.ToLower(config.Type.ValueString()) == "vm" {
		var vmConfig InstanceResourceVmModel
		diags = config.Vm.As(ctx, &vmConfig, basetypes.ObjectAsOptions{})
		resp.Diagnostics.Append(diags...)

		vmDetails := &northbound.VmDetails{}

		if !vmConfig.CloudInit.IsUnknown() {
			var cloudInitConfig InstanceResourceVmCloudInitModel
			diags = vmConfig.CloudInit.As(ctx, &cloudInitConfig, basetypes.ObjectAsOptions{})
			resp.Diagnostics.Append(diags...)

			vmDetails.CloudInit = &beanstackTypes.CloudInitData{
				Vendor:  cloudInitConfig.VendorData.ValueString(),
				Meta:    cloudInitConfig.Metadata.ValueString(),
				User:    cloudInitConfig.UserData.ValueString(),
				Network: cloudInitConfig.Network.ValueString(),
			}
		}

		createInstanceRequest.Details = &northbound.CreateInstanceRequest_VmDetails{
			VmDetails: vmDetails,
		}
	}

	if diags.HasError() {
		return
	}

	response, err := r.client.InstanceService().CreateInstance(ctx, createInstanceRequest)
	if err != nil {
		resp.Diagnostics.AddError("failed to create instance", err.Error())
		return
	}

	if !config.Id.IsUnknown() && !config.Id.IsNull() && config.Id.ValueString() != response.Id {
		resp.Diagnostics.AddError("id mismatch", "the instance ID sent to the server does not match the instance ID the server sent back")
	} else {
		config.Id = types.StringValue(response.Id)
	}

	var networkModels []types.Object

	for _, ni := range response.GetNetworks() {
		networkModel := InstanceResourceNetworkModel{
			Id:         types.StringValue(ni.Id),
			MacAddress: types.StringValue(ni.MacAddress),
		}

		obj, diags := types.ObjectValueFrom(ctx, networkModel.AttributeTypes(), networkModel)
		resp.Diagnostics.Append(diags...)

		networkModels = append(networkModels, obj)
	}

	config.Networks, diags = types.ListValueFrom(ctx, types.ObjectType{AttrTypes: InstanceResourceNetworkModel{}.AttributeTypes()}, networkModels)
	resp.Diagnostics.Append(diags...)

	diags = resp.State.Set(ctx, config)
	resp.Diagnostics.Append(diags...)
}

func (r *InstanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state InstanceResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)

	response, err := r.client.InstanceService().InspectInstance(ctx, &northbound.InspectInstanceRequest{
		Identifier: state.Id.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("request to beanstack failed", err.Error())
	}

	// TODO: update state
	_ = response

	diags = resp.State.Set(ctx, state)
	resp.Diagnostics.Append(diags...)
}

func (r *InstanceResource) Update(_ context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError(
		"Not implemented",
		"Update is not implemented",
	)
}

func (r *InstanceResource) Delete(_ context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	resp.Diagnostics.AddError(
		"Not implemented",
		"Delete is not implemented",
	)
}
