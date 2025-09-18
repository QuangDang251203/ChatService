package room

import (
	"context"
	"errors"
	"time"

	"chatService/internal/domain"
	"chatService/internal/log"

	"go.uber.org/zap"
)

// Các lỗi nghiệp vụ
var (
	ErrRoomNotFound   = errors.New("room not found")
	ErrAlreadyMember  = errors.New("user already member of room")
	ErrNotMember      = errors.New("user is not a member of room")
	ErrInvalidRoom    = errors.New("invalid room")
	ErrCreateRoomFail = errors.New("create room failed")
)

// Repository interface (nếu repo của bạn chưa có những method này,
// hãy bổ sung vào file repository)

type Service struct {
	repo   Repository
	logger *log.LoggerZap
}

func NewService(repo Repository, logger *log.LoggerZap) *Service {
	return &Service{repo: repo, logger: logger}
}

func (s *Service) l() *zap.Logger {
	if s.logger == nil {
		return zap.NewNop()
	}
	return s.logger.Logger
}

// Create creates a new room (public by default)
func (s *Service) Create(ctx context.Context, name string, createdBy int64) (*domain.Room, error) {
	if name == "" {
		return nil, ErrInvalidRoom
	}
	r := &domain.Room{
		Name:      name,
		IsPrivate: false,
		CreatedBy: createdBy,
		CreatedAt: time.Now(),
	}
	if err := s.repo.Create(ctx, r); err != nil {
		s.l().Error("create room failed", zap.Error(err), zap.String("name", name))
		return nil, ErrCreateRoomFail
	}
	// Optionally auto-add creator as member
	if err := s.repo.AddMember(ctx, r.ID, createdBy); err != nil {
		s.l().Warn("auto-add creator to room failed", zap.Int64("room_id", r.ID), zap.Int64("user_id", createdBy), zap.Error(err))
	}
	return r, nil
}
func (s *Service) IsMember(ctx context.Context, roomID, userID int64) (bool, error) {
	return s.repo.IsMember(ctx, roomID, userID)
}

// List returns rooms with pagination (offset-based)
func (s *Service) List(ctx context.Context, limit, offset int) ([]domain.Room, error) {
	if limit <= 0 {
		limit = 50
	}
	rs, err := s.repo.List(ctx, limit, offset)
	if err != nil {
		s.l().Error("list rooms failed", zap.Error(err))
		return nil, err
	}
	return rs, nil
}
func (s *Service) ListUser(ctx context.Context, roomID, userID int64) ([]domain.User, error) {
	rs, err := s.repo.ListUser(ctx, roomID, userID)
	if err != nil {
		s.l().Warn("Get list user fail", zap.Error(err))
		return nil, err
	}
	return rs, nil
}

func (s *Service) Leave(ctx context.Context, roomID, userID int64) error {
	return s.repo.Leave(ctx, roomID, userID)
}

// Join adds user to the room members.
// If already a member, returns ErrAlreadyMember.
func (s *Service) Join(ctx context.Context, roomID, userID int64) error {
	// check room exists
	r, err := s.repo.GetByID(ctx, roomID)
	if err != nil {
		s.l().Error("get room failed", zap.Int64("room_id", roomID), zap.Error(err))
		return err
	}
	if r == nil {
		return ErrRoomNotFound
	}

	ok, err := s.repo.IsMember(ctx, roomID, userID)
	if err != nil {
		s.l().Error("isMember check failed", zap.Int64("room_id", roomID), zap.Int64("user_id", userID), zap.Error(err))
		return err
	}
	if ok {
		return ErrAlreadyMember
	}

	if err := s.repo.AddMember(ctx, roomID, userID); err != nil {
		s.l().Error("add member failed", zap.Int64("room_id", roomID), zap.Int64("user_id", userID), zap.Error(err))
		return err
	}
	s.l().Info("user joined room", zap.Int64("room_id", roomID), zap.Int64("user_id", userID))
	return nil
}
