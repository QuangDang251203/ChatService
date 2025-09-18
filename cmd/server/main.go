package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"chatService/config"
	"chatService/internal/app/message"
	"chatService/internal/app/room"
	"chatService/internal/app/user"
	"chatService/internal/infrastructure/jwt"
	pg "chatService/internal/infrastructure/postgres"
	"chatService/internal/infrastructure/pubsub"
	red "chatService/internal/infrastructure/redis"
	grpcimpl "chatService/internal/interfaces/grpc"
	userHttp "chatService/internal/interfaces/http"
	"chatService/internal/log"
	pb "chatService/proto"

	"go.uber.org/zap"
	"google.golang.org/grpc"
)

func main() {
	cfg := config.LoadConfig()

	logger := log.NewLogger()
	defer logger.Sync()
	zap.L().Info("logger initialized")

	db := pg.ConnectPostgres(cfg)
	defer db.Close()
	zap.L().Info("connected to postgres")

	rdb := red.ConnectRedis(cfg)
	defer rdb.Close()
	zap.L().Info("connected to redis")

	jwtSvc := jwt.NewJWTService(cfg.JWTSecret)

	// repos & services
	userRepo := user.NewPostgresUserRepository(db)
	userSvc := user.NewService(userRepo, logger)
	msgRepo := message.NewPostgresRepo(db)
	roomRepo := room.NewPostgresRepo(db)
	roomSvc := room.NewService(roomRepo, logger)

	// start broker before server
	broker := pubsub.NewBroker(rdb)

	rl := red.NewRedisRateLimiter(rdb, cfg.MessageLimit, time.Duration(cfg.MessageWindowSeconds)*time.Second, cfg.RateLimitPrefix)
	// HTTP handlers
	userHandler := userHttp.NewUserHandler(userSvc, jwtSvc, logger)
	msgSvc := message.NewService(msgRepo, broker, rl, logger, roomSvc)
	roomHandler := userHttp.NewRoomHandler(roomSvc, logger)
	messageHandler := userHttp.NewMessageHandler(msgSvc, logger)
	mux := http.NewServeMux()
	userHttp.RegisterRoutes(mux, userHandler, roomHandler, messageHandler, jwtSvc, logger)
	httpSrv := &http.Server{Addr: ":" + cfg.ServerPort, Handler: mux}

	// gRPC server
	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		zap.L().Fatal("listen failed", zap.Error(err))
	}
	grpcSrv := grpc.NewServer()
	chatSrv := grpcimpl.NewChatServiceServer(msgSvc, userSvc, broker, logger)
	pb.RegisterChatServiceServer(grpcSrv, chatSrv)

	// run HTTP and gRPC concurrently
	go func() {
		zap.L().Info("starting http", zap.String("addr", httpSrv.Addr))
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			zap.L().Fatal("http failed", zap.Error(err))
		}
	}()

	go func() {
		zap.L().Info("starting grpc", zap.String("addr", ":"+cfg.GRPCPort))
		if err := grpcSrv.Serve(lis); err != nil {
			zap.L().Fatal("grpc failed", zap.Error(err))
		}
	}()

	// graceful shutdown
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	zap.L().Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	grpcSrv.GracefulStop()
	broker.Cancel() // implement Cancel() if needed
}
