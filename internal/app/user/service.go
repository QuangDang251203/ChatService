package user

import (
	"context"
	"errors"
	"strings"

	"chatService/internal/domain"
	"chatService/internal/log"

	"github.com/lib/pq"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserExists       = errors.New("username already exists")
	ErrInvalidUsername  = errors.New("invalid username")
	ErrInvalidPassword  = errors.New("invalid password")
	ErrPasswordTooShort = errors.New("password must be at least 6 characters")
)

type Service struct {
	repo   Repository
	logger *log.LoggerZap
}

func NewService(repo Repository, logger *log.LoggerZap) *Service {
	return &Service{repo: repo, logger: logger}
}

func (s *Service) log() *zap.Logger {
	if s.logger == nil {
		return zap.NewNop()
	}
	return s.logger.Logger
}

func (s *Service) Register(ctx context.Context, username, password string, displayName *string) (*domain.User, error) {
	l := s.log()
	l.Debug("register attempt", zap.String("username", username))
	username = strings.TrimSpace(username)
	if username == "" {
		l.Warn("empty username")
		return nil, ErrInvalidUsername
	}
	if len(password) < 6 {
		l.Warn("password too short", zap.String("username", username))
		return nil, ErrPasswordTooShort
	}
	existing, err := s.repo.GetByUserName(ctx, username)
	if err != nil {
		l.Error("repo.GetByUserName", zap.Error(err))
		return nil, err
	}
	if existing != nil {
		l.Info("username exists", zap.String("username", username))
		return nil, ErrUserExists
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		l.Error("bcrypt failed", zap.Error(err))
		return nil, err
	}
	u := &domain.User{
		Username:     username,
		PasswordHash: string(hash),
		DisplayName:  displayName,
	}
	if err := s.repo.CreateUser(ctx, u); err != nil {
		if pgErr, ok := err.(*pq.Error); ok {
			if string(pgErr.Code) == "23505" {
				return nil, ErrUserExists
			}
		}
		l.Error("create user failed", zap.Error(err))
		return nil, err
	}
	u.PasswordHash = ""
	l.Info("user created", zap.Int64("id", u.ID), zap.String("username", u.Username))
	return u, nil
}

func (s *Service) Authenticate(ctx context.Context, username, password string) (*domain.User, error) {
	l := s.log()
	u, err := s.repo.GetByUserName(ctx, username)
	if err != nil {
		l.Error("repo error", zap.Error(err))
		return nil, err
	}
	if u == nil {
		return nil, errors.New("invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, errors.New("invalid credentials")
	}
	u.PasswordHash = ""
	return u, nil
}
