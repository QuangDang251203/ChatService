package grpcimpl

import (
	"context"
	"fmt"
	"time"

	"chatService/internal/app/message"
	"chatService/internal/app/user"
	"chatService/internal/infrastructure/pubsub"
	"chatService/internal/log"
	pb "chatService/proto"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ChatServiceServer now depends on message.Service (not Repository)
type ChatServiceServer struct {
	pb.UnimplementedChatServiceServer
	msgSvc  *message.Service
	userSvc *user.Service
	broker  *pubsub.Broker
	logger  *log.LoggerZap
}

func NewChatServiceServer(msgSvc *message.Service, userSvc *user.Service, broker *pubsub.Broker, logger *log.LoggerZap) *ChatServiceServer {
	return &ChatServiceServer{
		msgSvc:  msgSvc,
		userSvc: userSvc,
		broker:  broker,
		logger:  logger,
	}
}

func (s *ChatServiceServer) SendMessage(ctx context.Context, req *pb.SendMessageRequest) (*pb.SendMessageResponse, error) {
	// authentication: read user_id from context (set by interceptor)
	uidI := ctx.Value("user_id")
	if uidI == nil {
		return nil, status.Error(codes.Unauthenticated, "unauthenticated")
	}
	userID := uidI.(int64)

	// delegate to message.Service (applies validation + rate limiter + publish)
	msg, err := s.msgSvc.SendMessage(ctx, req.RoomId, userID, req.Content)
	if err != nil {
		s.logger.Error("send message failed", zap.Error(err))

		switch err {
		case message.ErrEmptyMessage:
			return nil, status.Error(codes.InvalidArgument, err.Error())
		case message.ErrMessageTooLong:
			return nil, status.Error(codes.InvalidArgument, err.Error())
		case message.ErrRateLimited:
			return nil, status.Error(codes.ResourceExhausted, "rate limited")
		case message.ErrRoomNotFound:
			return nil, status.Error(codes.NotFound, err.Error())
		default:
			return nil, status.Error(codes.Internal, "internal error")
		}
	}

	// success
	return &pb.SendMessageResponse{MessageId: msg.ID, Status: "ok"}, nil
}

func (s *ChatServiceServer) JoinRoom(req *pb.JoinRoomRequest, stream pb.ChatService_JoinRoomServer) error {
	uidI := stream.Context().Value("user_id")
	if uidI == nil {
		return fmt.Errorf("unauthorized")
	}
	userID := uidI.(int64)
	roomID := req.RoomId

	sid := fmt.Sprintf("%d-%d", userID, time.Now().UnixNano())
	ch := s.broker.Subscribe(roomID, sid)
	defer s.broker.Unsubscribe(roomID, sid)

	// forward messages to stream
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case m := <-ch:
			if err := stream.Send(m); err != nil {
				s.logger.Error("stream send failed", zap.Error(err))
				return err
			}
		}
	}
}
