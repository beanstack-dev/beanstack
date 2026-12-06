package violations

import (
	"strings"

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
