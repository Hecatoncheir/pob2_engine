package grpcapi

import (
	"context"
	"errors"

	pb "github.com/Hecatoncheir/pob2_engine/gen/go/pob2/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type commandTargetKey struct{}

type commandTarget struct {
	client  *Client
	session string
}

// WithCommandTarget закрепляет цель за одним вызовом инструмента.
func WithCommandTarget(ctx context.Context, client *Client, session string) context.Context {
	return context.WithValue(ctx, commandTargetKey{}, commandTarget{client, session})
}

// NewTargetedClient использует соединение и сессию из контекста каждого вызова.
func NewTargetedClient() *Client {
	return &Client{
		rpc:          pb.NewSessionServiceClient(targetedTransport{}),
		capabilities: []string{"library.metadata", "build.history"},
	}
}

type targetedTransport struct{}

func (targetedTransport) Invoke(ctx context.Context, method string, args, reply any, opts ...grpc.CallOption) error {
	target, err := targetFromContext(ctx)
	if err != nil {
		return err
	}
	setCommandSession(args, target.session)
	return target.client.conn.Invoke(ctx, method, args, reply, opts...)
}

func (targetedTransport) NewStream(ctx context.Context, desc *grpc.StreamDesc, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	target, err := targetFromContext(ctx)
	if err != nil {
		return nil, err
	}
	stream, err := target.client.conn.NewStream(ctx, desc, method, opts...)
	if err != nil {
		return nil, err
	}
	return targetedStream{ClientStream: stream, session: target.session}, nil
}

func targetFromContext(ctx context.Context) (commandTarget, error) {
	target, ok := ctx.Value(commandTargetKey{}).(commandTarget)
	if !ok || target.client == nil || target.session == "" {
		return commandTarget{}, errors.New("не выбрана открытая сессия PoB II")
	}
	return target, nil
}

type targetedStream struct {
	grpc.ClientStream
	session string
}

func (s targetedStream) SendMsg(message any) error {
	setCommandSession(message, s.session)
	return s.ClientStream.SendMsg(message)
}

func setCommandSession(value any, session string) {
	if message, ok := value.(proto.Message); ok {
		fields := message.ProtoReflect()
		if field := fields.Descriptor().Fields().ByName("session_id"); field != nil {
			fields.Set(field, protoreflect.ValueOfString(session))
		}
	}
}
