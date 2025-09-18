package message

import (
	"context"
	"errors"
	"strings"
	"time"

	"chatService/internal/app/room"
	"chatService/internal/domain"
	"chatService/internal/infrastructure/pubsub"
	"chatService/internal/log"

	pb "chatService/proto"

	"go.uber.org/zap"
)

// Errors
var (
	ErrRoomNotFound    = errors.New("room not found")
	ErrRateLimited     = errors.New("rate limited")
	ErrEmptyMessage    = errors.New("empty message")
	ErrMessageTooLong  = errors.New("message too long")
	ErrSendMessageFail = errors.New("send message failed")
)

// RateLimiter is optional interface for rate limiting (if nil, rate limiting disabled)
type RateLimiter interface {
	Allow(ctx context.Context, userID int64) (bool, error)
}

type Service struct {
	repo    Repository
	broker  *pubsub.Broker
	limiter RateLimiter
	logger  *log.LoggerZap
	// optional: room service to check membership if desired
	roomSvc *room.Service
}

func NewService(repo Repository, broker *pubsub.Broker, limiter RateLimiter, logger *log.LoggerZap, roomSvc *room.Service) *Service {
	return &Service{repo: repo, broker: broker, limiter: limiter, logger: logger, roomSvc: roomSvc}
}

func (s *Service) l() *zap.Logger {
	if s.logger == nil {
		return zap.NewNop()
	}
	return s.logger.Logger
}

// SendMessage performs business logic to store and broadcast a message.
// Returns the saved domain.Message on success.
func (s *Service) SendMessage(ctx context.Context, roomID, userID int64, content string) (*domain.Message, error) {
	// validation
	content = stringTrim(content)
	if content == "" {
		return nil, ErrEmptyMessage
	}
	if len(content) > 2000 { // arbitrary max length; adjust as needed
		return nil, ErrMessageTooLong
	}
	if s.roomSvc != nil {
		isMember, err := s.roomSvc.IsMember(ctx, roomID, userID)
		if err != nil {
			s.l().Error("failed to check room membership", zap.Error(err))
			return nil, err
		}
		if !isMember {
			return nil, errors.New("user is not a member of this room")
		}
	}
	// rate limit
	if s.limiter != nil {
		ok, err := s.limiter.Allow(ctx, userID)
		if err != nil {
			s.l().Error("rate limiter error", zap.Error(err), zap.Int64("user_id", userID))
			// be conservative: deny on error
			return nil, err
		}
		if !ok {
			s.l().Info("rate limited", zap.Int64("user_id", userID))
			return nil, ErrRateLimited
		}
	}

	// create message in DB
	m := &domain.Message{
		RoomID:    roomID,
		UserID:    userID,
		Content:   content,
		CreatedAt: time.Now(), // repo will override created_at from DB return if using RETURNING
	}
	if err := s.repo.Create(ctx, m); err != nil {
		s.l().Error("repo.Create failed", zap.Error(err))
		return nil, ErrSendMessageFail
	}

	// publish to broker (so local instances forward to streams)
	msgProto := &pb.Message{
		Id:        m.ID,
		RoomId:    m.RoomID,
		UserId:    m.UserID,
		Content:   m.Content,
		CreatedAt: m.CreatedAt.Format(time.RFC3339),
	}
	if s.broker != nil {
		if err := s.broker.PublishMessage(ctx, m.RoomID, msgProto); err != nil {
			// publish failure shouldn't break the success of storing message,
			// but log it so operators can react.
			s.l().Error("publish message failed", zap.Error(err), zap.Int64("room_id", m.RoomID), zap.Int64("message_id", m.ID))
		}
	} else {
		s.l().Warn("broker is nil: message will not be broadcasted", zap.Int64("message_id", m.ID))
	}

	s.l().Info("message sent", zap.Int64("id", m.ID), zap.Int64("room_id", m.RoomID), zap.Int64("user_id", m.UserID))
	return m, nil
}

// History fetches messages for a room. cursorID = last seen message id for pagination (returns messages older than cursor)
func (s *Service) History(ctx context.Context, roomID int64, limit int, cursorID int64) ([]domain.Message, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	// Only use cache for newest page (cursorID == 0)
	if cursorID == 0 && s.broker != nil {
		if msgs, err := s.broker.GetHistory(ctx, roomID, limit); err == nil && len(msgs) > 0 {
			s.l().Info("history served from redis cache", zap.Int64("room_id", roomID), zap.Int("count", len(msgs)))
			return msgs, nil
		}
		// cache miss -> fallback to DB
	}

	// fallback to DB
	rows, err := s.repo.History(ctx, roomID, limit, cursorID)
	if err != nil {
		s.l().Error("history fetch failed (db)", zap.Error(err), zap.Int64("room_id", roomID))
		return nil, err
	}

	// populate redis for newest page
	if cursorID == 0 && s.broker != nil && len(rows) > 0 {
		// rows assumed ordered newest-first; to LPUSH newest-first we need to push from oldest->newest
		for i := len(rows) - 1; i >= 0; i-- {
			m := rows[i]
			pm := &pb.Message{
				Id:        m.ID,
				RoomId:    m.RoomID,
				UserId:    m.UserID,
				Content:   m.Content,
				CreatedAt: m.CreatedAt.Format(time.RFC3339),
			}
			if err := s.broker.SaveHistory(ctx, roomID, pm); err != nil {
				s.l().Warn("failed to save history to redis", zap.Error(err), zap.Int64("room_id", roomID), zap.Int64("message_id", m.ID))
			}
		}
	}

	return rows, nil
}

// helper trim (simple)
func stringTrim(s string) string {
	// simple trim - you can use strings.TrimSpace
	return strings.TrimSpace(s)
}
