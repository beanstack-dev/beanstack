package volume

import (
	"beanstack/api/types"
	"fmt"
)

type Item struct {
	ID                 string  `json:"id" yaml:"id"`
	Name               string  `json:"name" yaml:"name"`
	Serial             string  `json:"serial,omitempty" yaml:"serial,omitempty"`
	PoolID             string  `json:"poolId,omitempty" yaml:"poolId,omitempty"`
	Pool               string  `json:"pool" yaml:"pool"`
	NodeID             *string `json:"nodeId,omitempty" yaml:"nodeId,omitempty"`
	Size               string  `json:"size" yaml:"size"`
	SizeBytes          uint64  `json:"sizeBytes" yaml:"sizeBytes"`
	Content            string  `json:"content" yaml:"content"`
	Status             string  `json:"status" yaml:"status"`
	StatusError        *string `json:"statusError" yaml:"statusError"`
	AttachedInstanceID *string `json:"attachedInstanceId,omitempty" yaml:"attachedInstanceId,omitempty"`
	AttachedInstance   *string `json:"attachedInstance" yaml:"attachedInstance"`
	Destination        *string `json:"destination,omitempty" yaml:"destination,omitempty"`
}

func cell(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

func (v Item) StatusErrorCell() string {
	return cell(v.StatusError)
}

func (v Item) AttachedInstanceCell() string {
	return cell(v.AttachedInstance)
}

func (v Item) DestinationCell() string {
	return cell(v.Destination)
}

func (v Item) NodeIDCell() string {
	return cell(v.NodeID)
}

func (v Item) AttachedInstanceIDCell() string {
	return cell(v.AttachedInstanceID)
}

func formatVolumeContent(content types.VolumeContent) (string, error) {
	switch content {
	case types.VolumeContent_VOLUME_CONTENT_BLOCK:
		return "block", nil

	case types.VolumeContent_VOLUME_CONTENT_FILESYSTEM:
		return "filesystem", nil

	default:
		return "", fmt.Errorf("unknown volume content: %s", content)
	}
}

func formatVolumeStatus(status types.VolumeStatus) (string, error) {
	switch status {
	case types.VolumeStatus_VOLUME_STATUS_PENDING:
		return "pending", nil

	case types.VolumeStatus_VOLUME_STATUS_READY:
		return "ready", nil

	case types.VolumeStatus_VOLUME_STATUS_DELETING:
		return "deleting", nil

	default:
		return "", fmt.Errorf("unknown volume status: %s", status)
	}
}
