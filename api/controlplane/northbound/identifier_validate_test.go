package northbound

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type validator interface {
	Validate() error
}

func TestEveryLookupRefusesAnEmptyReference(t *testing.T) {
	t.Parallel()

	name := "renamed"

	cases := map[string]struct {
		request validator
		field   string
	}{
		"DeleteImage":       {&DeleteImageRequest{}, "identifier"},
		"RenameImage":       {&RenameImageRequest{NewName: name}, "identifier"},
		"ModifyInstance":    {&ModifyInstanceRequest{}, "identifier"},
		"InspectInstance":   {&InspectInstanceRequest{}, "identifier"},
		"GetStatus":         {&GetStatusRequest{}, "identifier"},
		"StartInstance":     {&StartInstanceRequest{}, "identifier"},
		"RestartInstance":   {&RestartInstanceRequest{}, "identifier"},
		"StopInstance":      {&StopInstanceRequest{}, "identifier"},
		"DeleteInstance":    {&DeleteInstanceRequest{}, "identifier"},
		"OpenSerialConsole": {&OpenSerialConsoleRequest{}, "identifier"},
		"ModifyNetwork":     {&ModifyNetworkRequest{Name: &name}, "identifier"},
		"DeleteNetwork":     {&DeleteNetworkRequest{}, "identifier"},
		"InspectNetwork":    {&InspectNetworkRequest{}, "identifier"},
		"DeletePool":        {&DeletePoolRequest{}, "identifier"},
		"InspectPool":       {&InspectPoolRequest{}, "identifier"},
		"AttachVip":         {&AttachVipRequest{Instance: "instance"}, "identifier"},
		"DetachVip":         {&DetachVipRequest{Instance: "instance"}, "identifier"},
		"DeleteVip":         {&DeleteVipRequest{}, "identifier"},
		"InspectVip":        {&InspectVipRequest{}, "identifier"},
		"DeleteVolume":      {&DeleteVolumeRequest{}, "identifier"},
		"InspectVolume":     {&InspectVolumeRequest{}, "identifier"},
		"AttachVolume":      {&AttachVolumeRequest{Instance: "instance"}, "volume"},
		"DetachVolume":      {&DetachVolumeRequest{}, "volume"},
	}

	for description, c := range cases {
		t.Run(description, func(t *testing.T) {
			t.Parallel()

			// act
			err := c.request.Validate()

			// assert
			assert.Equal(t, map[string]string{c.field: "must not be empty"}, fieldViolations(t, err))
		})
	}
}
