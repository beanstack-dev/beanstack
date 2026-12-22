package resources

import (
	"beanstack/api/controlplane/northbound"
	beanstackTypes "beanstack/api/types"
	"context"
	"fmt"
	beanstack "provider/internal/client"
	"provider/validators"
	"slices"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type InstanceVolumeModel struct {
	VolumeID    types.String `tfsdk:"volume_id"`
	Destination types.String `tfsdk:"destination"`
}

func (InstanceVolumeModel) AttributeTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"volume_id":   types.StringType,
		"destination": types.StringType,
	}
}

type instanceVolume struct {
	volumeID    string
	destination string
}

func instanceVolumeBlock() schema.SetNestedBlock {
	const replaceContainers = "changing the volumes of a container forces a replacement"

	return schema.SetNestedBlock{
		Description: "The beanstack_volume volumes attached to the instance. The block is the whole list: a volume attached some other way is detached on the next apply. A volume in a local pool only attaches if the instance is placed on the volume's node, which this provider cannot choose.",
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				"volume_id": schema.StringAttribute{
					Required:    true,
					Description: "The ID of the volume.",
					Validators: []validator.String{
						validators.UUID(),
					},
				},
				"destination": schema.StringAttribute{
					Optional:    true,
					Description: "Where a container mounts a filesystem volume. Not set for a block volume.",
				},
			},
		},
		PlanModifiers: []planmodifier.Set{
			setplanmodifier.RequiresReplaceIf(isContainerPlan, replaceContainers, replaceContainers),
		},
	}
}

func isContainerPlan(ctx context.Context, req planmodifier.SetRequest, resp *setplanmodifier.RequiresReplaceIfFuncResponse) {
	var container types.Object

	diags := req.Plan.GetAttribute(ctx, path.Root("container"), &container)
	resp.Diagnostics.Append(diags...)

	resp.RequiresReplace = !container.IsNull()
}

func instanceVolumesOf(ctx context.Context, set types.Set) ([]instanceVolume, []diag.Diagnostic) {
	var models []InstanceVolumeModel

	diags := set.ElementsAs(ctx, &models, false)

	volumes := make([]instanceVolume, 0, len(models))
	for _, model := range models {
		volumes = append(volumes, instanceVolume{
			volumeID:    model.VolumeID.ValueString(),
			destination: model.Destination.ValueString(),
		})
	}

	return volumes, diags
}

func volumesSet(volumes []*northbound.AttachedVolume) (types.Set, []error) {
	var errs []error

	values := make([]attr.Value, 0, len(volumes))

	for _, volume := range volumes {
		object, diags := types.ObjectValue(InstanceVolumeModel{}.AttributeTypes(), map[string]attr.Value{
			"volume_id":   types.StringValue(volume.GetId()),
			"destination": optionalString(volume.GetDestination()),
		})
		errs = append(errs, diagErrors(diags.Errors())...)
		values = append(values, object)
	}

	set, diags := types.SetValue(types.ObjectType{AttrTypes: InstanceVolumeModel{}.AttributeTypes()}, values)
	errs = append(errs, diagErrors(diags.Errors())...)

	return set, errs
}

func volumesMissingFrom(volumes []instanceVolume, others []instanceVolume) []instanceVolume {
	var missing []instanceVolume

	for _, volume := range volumes {
		if !slices.Contains(others, volume) {
			missing = append(missing, volume)
		}
	}

	return missing
}

func attachVolumes(ctx context.Context, client *beanstack.Client, instanceID string, volumes []instanceVolume) error {
	for _, volume := range volumes {
		_, err := client.VolumeService().AttachVolume(ctx, connect.NewRequest(&northbound.AttachVolumeRequest{
			Volume:      volume.volumeID,
			Instance:    instanceID,
			Destination: volume.destination,
		}))
		if err != nil {
			return fmt.Errorf("attaching volume %s: %w", volume.volumeID, err)
		}
	}

	return nil
}

func detachVolumes(ctx context.Context, client *beanstack.Client, volumes []instanceVolume) error {
	for _, volume := range volumes {
		_, err := client.VolumeService().DetachVolume(ctx, connect.NewRequest(&northbound.DetachVolumeRequest{
			Volume: volume.volumeID,
		}))
		if err != nil {
			return fmt.Errorf("detaching volume %s: %w", volume.volumeID, err)
		}
	}

	return nil
}

func (r *InstanceResource) setRunning(ctx context.Context, id string, running bool) error {
	if running {
		_, err := r.client.InstanceService().StartInstance(ctx, connect.NewRequest(&northbound.StartInstanceRequest{Identifier: id}))
		if err != nil {
			return fmt.Errorf("starting instance: %w", err)
		}

		_, err = r.waitForStatus(ctx, id, beanstackTypes.InstanceStatus_INSTANCE_STATUS_RUNNING)

		return err
	}

	_, err := r.client.InstanceService().StopInstance(ctx, connect.NewRequest(&northbound.StopInstanceRequest{Identifier: id}))
	if err != nil {
		return fmt.Errorf("stopping instance: %w", err)
	}

	_, err = r.waitForStatus(ctx, id, beanstackTypes.InstanceStatus_INSTANCE_STATUS_STOPPED)

	return err
}

func (r *InstanceResource) changeInPlace(ctx context.Context, plan InstanceResourceModel, state InstanceResourceModel) error {
	id := state.ID.ValueString()
	running := state.Running.ValueBool()

	planned, diags := instanceVolumesOf(ctx, plan.Volumes)
	if len(diags) > 0 {
		return fmt.Errorf("reading planned volumes: %v", diags)
	}

	attached, diags := instanceVolumesOf(ctx, state.Volumes)
	if len(diags) > 0 {
		return fmt.Errorf("reading attached volumes: %v", diags)
	}

	detach := volumesMissingFrom(attached, planned)
	attach := volumesMissingFrom(planned, attached)

	if len(detach)+len(attach) > 0 {
		if running && plan.Running.ValueBool() && !plan.AllowStoppingForUpdate.ValueBool() {
			return fmt.Errorf("changing the volumes of a running instance stops it, set allow_stopping_for_update = true to allow that")
		}

		if running {
			err := r.setRunning(ctx, id, false)
			if err != nil {
				return err
			}

			running = false
		}

		err := detachVolumes(ctx, r.client, detach)
		if err != nil {
			return err
		}

		err = attachVolumes(ctx, r.client, id, attach)
		if err != nil {
			return err
		}
	}

	if plan.Running.ValueBool() != running {
		return r.setRunning(ctx, id, plan.Running.ValueBool())
	}

	return nil
}
