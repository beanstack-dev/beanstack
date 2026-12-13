package northbound

import (
	"beanstack/internal/shared/violations"
	"net/netip"

	"github.com/google/uuid"
)

func (req *CreateVipRequest) Validate() error {
	var v violations.List

	if req.GetName() == "" {
		v.Add("name", "must not be empty")
	} else if _, err := uuid.Parse(req.GetName()); err == nil {
		v.Add("name", "must not be a uuid")
	}

	if req.GetNetwork() == "" && req.GetAddress() == "" {
		v.Add("address", "must be set for an external vip, beanstack has no subnet to allocate from")
	}

	if req.GetAddress() != "" {
		address, err := netip.ParseAddr(req.GetAddress())
		if err != nil || !address.Is4() {
			v.Add("address", "must be a valid IPv4 address")
		}
	}

	return v.Err()
}

func (req *AttachVipRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	if req.GetInstance() == "" {
		v.Add("instance", "must not be empty")
	}

	return v.Err()
}

func (req *DetachVipRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	if req.GetInstance() == "" {
		v.Add("instance", "must not be empty")
	}

	return v.Err()
}

func (req *DeleteVipRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}

func (req *InspectVipRequest) Validate() error {
	var v violations.List

	if req.GetIdentifier() == "" {
		v.Add("identifier", "must not be empty")
	}

	return v.Err()
}
