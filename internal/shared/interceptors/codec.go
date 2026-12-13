package interceptors

import (
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type strictJSONCodec struct {
	name string
}

func strictJSONCodecs() []connect.Codec {
	return []connect.Codec{
		strictJSONCodec{name: "json"},
		strictJSONCodec{name: "json; charset=utf-8"},
	}
}

func (c strictJSONCodec) Name() string {
	return c.name
}

func (c strictJSONCodec) Marshal(message any) ([]byte, error) {
	protoMessage, ok := message.(proto.Message)
	if !ok {
		return nil, fmt.Errorf("%T is not a proto message", message)
	}

	return protojson.MarshalOptions{}.Marshal(protoMessage)
}

func (c strictJSONCodec) Unmarshal(data []byte, message any) error {
	protoMessage, ok := message.(proto.Message)
	if !ok {
		return fmt.Errorf("%T is not a proto message", message)
	}

	if len(data) == 0 {
		return errors.New("zero-length payload is not a valid JSON object")
	}

	err := protojson.UnmarshalOptions{DiscardUnknown: false}.Unmarshal(data, protoMessage)
	if err != nil {
		return fmt.Errorf("unmarshal into %T: %w", message, err)
	}

	return nil
}
