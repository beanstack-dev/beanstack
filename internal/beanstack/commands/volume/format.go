package volume

import (
	"beanstack/api/types"
	"fmt"
)

type VolumeItem struct {
	Id                 string  `json:"id" yaml:"id"`
	Name               string  `json:"name" yaml:"name"`
	Serial             string  `json:"serial,omitempty" yaml:"serial,omitempty"`
	PoolId             string  `json:"poolId,omitempty" yaml:"poolId,omitempty"`
	Pool               string  `json:"pool" yaml:"pool"`
	NodeId             *string `json:"nodeId,omitempty" yaml:"nodeId,omitempty"`
	Size               string  `json:"size" yaml:"size"`
	SizeBytes          uint64  `json:"sizeBytes" yaml:"sizeBytes"`
	Content            string  `json:"content" yaml:"content"`
	Status             string  `json:"status" yaml:"status"`
	StatusError        *string `json:"statusError" yaml:"statusError"`
	AttachedInstanceId *string `json:"attachedInstanceId,omitempty" yaml:"attachedInstanceId,omitempty"`
	AttachedInstance   *string `json:"attachedInstance" yaml:"attachedInstance"`
	Destination        *string `json:"destination,omitempty" yaml:"destination,omitempty"`
}

func cell(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func (v VolumeItem) StatusErrorCell() string {
	return cell(v.StatusError)
}

func (v VolumeItem) AttachedInstanceCell() string {
	return cell(v.AttachedInstance)
}

func (v VolumeItem) DestinationCell() string {
	return cell(v.Destination)
}

func (v VolumeItem) NodeIdCell() string {
	return cell(v.NodeId)
}

func (v VolumeItem) AttachedInstanceIdCell() string {
	return cell(v.AttachedInstanceId)
}

func formatVolumeContent(content types.VolumeContent) (string, error) {
	switch content {
	case types.VolumeContent_VolumeContentBlock:
		return "block", nil

	case types.VolumeContent_VolumeContentFilesystem:
		return "filesystem", nil

	default:
		return "", fmt.Errorf("unknown volume content: %s", content)
	}
}

func formatVolumeStatus(status types.VolumeStatus) (string, error) {
	switch status {
	case types.VolumeStatus_VolumeStatusPending:
		return "pending", nil

	case types.VolumeStatus_VolumeStatusReady:
		return "ready", nil

	case types.VolumeStatus_VolumeStatusDeleting:
		return "deleting", nil

	default:
		return "", fmt.Errorf("unknown volume status: %s", status)
	}
}
