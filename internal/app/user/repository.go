package user

import (
	"chatService/internal/domain"
	"context"
)

type Repository interface {
	GetByUserName(ctx context.Context, username string) (*domain.User, error)
	CreateUser(ctx context.Context, user *domain.User) error
	GetByID(ctx context.Context, id int64) (*domain.User, error)
}
