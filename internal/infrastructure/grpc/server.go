package grpc

import (
	"context"
	"strings"

	intjwt "chatService/internal/infrastructure/jwt"
	"chatService/internal/log"

	"go.uber.org/zap"
	grpcpkg "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// NewServer creates a gRPC server with auth interceptors that
// validate JWT from metadata "authorization: Bearer <token>"
// and inject user_id into context as key "user_id".
func NewServer(jwtSvc *intjwt.JWTService, logger *log.LoggerZap, extraOpts ...grpcpkg.ServerOption) *grpcpkg.Server {
	if logger == nil {
		logger = log.NewLogger()
	}

	unary := unaryAuthInterceptor(jwtSvc, logger)
	stream := streamAuthInterceptor(jwtSvc, logger)

	opts := []grpcpkg.ServerOption{
		grpcpkg.UnaryInterceptor(unary),
		grpcpkg.StreamInterceptor(stream),
	}
	opts = append(opts, extraOpts...)

	return grpcpkg.NewServer(opts...)
}

func unaryAuthInterceptor(jwtSvc *intjwt.JWTService, logger *log.LoggerZap) grpcpkg.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpcpkg.UnaryServerInfo, handler grpcpkg.UnaryHandler) (interface{}, error) {
		uid, ok, err := extractUserIDFromMetadata(ctx, jwtSvc)
		if err != nil {
			logger.Error("grpc auth failed", zap.Error(err), zap.String("method", info.FullMethod))
			return nil, status.Error(codes.Unauthenticated, "unauthenticated")
		}
		if ok {
			ctx = context.WithValue(ctx, "user_id", uid)
		}
		return handler(ctx, req)
	}
}

func streamAuthInterceptor(jwtSvc *intjwt.JWTService, logger *log.LoggerZap) grpcpkg.StreamServerInterceptor {
	return func(srv interface{}, ss grpcpkg.ServerStream, info *grpcpkg.StreamServerInfo, handler grpcpkg.StreamHandler) error {
		uid, ok, err := extractUserIDFromMetadata(ss.Context(), jwtSvc)
		if err != nil {
			logger.Error("grpc auth failed", zap.Error(err), zap.String("method", info.FullMethod))
			return status.Error(codes.Unauthenticated, "unauthenticated")
		}
		if ok {
			wrapped := &serverStreamWithContext{ServerStream: ss, ctx: context.WithValue(ss.Context(), "user_id", uid)}
			return handler(srv, wrapped)
		}
		return handler(srv, ss)
	}
}

type serverStreamWithContext struct {
	grpcpkg.ServerStream
	ctx context.Context
}

func (w *serverStreamWithContext) Context() context.Context { return w.ctx }

func extractUserIDFromMetadata(ctx context.Context, jwtSvc *intjwt.JWTService) (int64, bool, error) {
	if jwtSvc == nil {
		return 0, false, status.Error(codes.Internal, "jwt service not configured")
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return 0, false, status.Error(codes.Unauthenticated, "missing metadata")
	}
	vals := md.Get("authorization")
	if len(vals) == 0 {
		// some clients send capitalized key
		vals = md.Get("Authorization")
	}
	if len(vals) == 0 {
		return 0, false, status.Error(codes.Unauthenticated, "missing authorization header")
	}
	auth := vals[0]
	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return 0, false, status.Error(codes.Unauthenticated, "invalid authorization header")
	}
	token := parts[1]
	uid, err := jwtSvc.Validate(token)
	if err != nil {
		return 0, false, err
	}
	return uid, true, nil
}
