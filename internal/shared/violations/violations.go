package violations

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"

	"github.com/google/uuid"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
)

type List struct {
	items []*errdetails.BadRequest_FieldViolation
}

func (l *List) Add(field string, description string) {
	l.items = append(l.items, &errdetails.BadRequest_FieldViolation{
		Field:       field,
		Description: description,
	})
}

func (l *List) RequireNotEmpty(field string, value string) {
	if value == "" {
		l.Add(field, "must not be empty")
	}
}

func (l *List) RequireUUID(field string, value string) {
	if value == "" {
		l.Add(field, "must not be empty")
		return
	}

	_, err := uuid.Parse(value)
	if err != nil {
		l.Add(field, "must be a valid uuid")
	}
}

func (l *List) RequirePositive(field string, value uint64) {
	if value == 0 {
		l.Add(field, "must be greater than 0")
	}
}

func (l *List) RequireSpecifiedEnum(field string, value int32, names map[int32]string) {
	if value == 0 {
		l.Add(field, "must be specified")
		return
	}

	_, known := names[value]
	if !known {
		l.Add(field, "must be a known value")
	}
}

func (l *List) RequireIPAddresses(field string, values []string) {
	for index, value := range values {
		_, err := netip.ParseAddr(value)
		if err != nil {
			l.Add(fmt.Sprintf("%s[%d]", field, index), "must be an ip address")
		}
	}
}

func (l *List) RequirePrefixIfSet(field string, value string) {
	if value == "" {
		return
	}

	_, err := netip.ParsePrefix(value)
	if err != nil {
		l.Add(field, "must be a prefix like 10.0.0.0/24")
	}
}

func (l *List) RequireMACAddress(field string, value string) {
	if value == "" {
		l.Add(field, "must not be empty")
		return
	}

	_, err := net.ParseMAC(value)
	if err != nil {
		l.Add(field, "must be a mac address")
	}
}

func (l *List) AddNested(prefix string, err error) {
	var nested *Error
	if !errors.As(err, &nested) {
		return
	}

	for _, item := range nested.items {
		l.Add(prefix+"."+item.GetField(), item.GetDescription())
	}
}

func (l *List) Err() error {
	if len(l.items) == 0 {
		return nil
	}

	return &Error{items: l.items}
}

type Error struct {
	items []*errdetails.BadRequest_FieldViolation
}

func (e *Error) Error() string {
	descriptions := make([]string, 0, len(e.items))
	for _, item := range e.items {
		descriptions = append(descriptions, item.GetField()+": "+item.GetDescription())
	}

	return "invalid request: " + strings.Join(descriptions, "; ")
}

func (e *Error) BadRequest() *errdetails.BadRequest {
	return &errdetails.BadRequest{FieldViolations: e.items}
}
