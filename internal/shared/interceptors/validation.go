package interceptors

import (
	"context"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Violations struct {
	items []*errdetails.BadRequest_FieldViolation
}

func (v *Violations) Add(field string, description string) {
	v.items = append(v.items, &errdetails.BadRequest_FieldViolation{
		Field:       field,
		Description: description,
	})
}

func (v *Violations) Err() error {
	if len(v.items) == 0 {
		return nil
	}

	st := status.New(codes.InvalidArgument, "invalid request")

	withDetails, err := st.WithDetails(&errdetails.BadRequest{FieldViolations: v.items})
	if err != nil {
		return st.Err()
	}

	return withDetails.Err()
}

type validatable interface {
	Validate() error
}

func UnaryValidationInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if v, ok := req.(validatable); ok {
			err := v.Validate()
			if err != nil {
				return nil, err
			}
		}

		return handler(ctx, req)
	}
}

type validatingServerStream struct {
	grpc.ServerStream
}

func (s *validatingServerStream) RecvMsg(m any) error {
	err := s.ServerStream.RecvMsg(m)
	if err != nil {
		return err
	}

	if v, ok := m.(validatable); ok {
		return v.Validate()
	}

	return nil
}

func StreamValidationInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		return handler(srv, &validatingServerStream{ServerStream: stream})
	}
}
