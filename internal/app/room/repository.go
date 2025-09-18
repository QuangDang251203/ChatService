package room

import (
	"chatService/internal/domain"
	"context"
)

type Repository interface {
	Create(ctx context.Context, r *domain.Room) error
	List(ctx context.Context, limit, offset int) ([]domain.Room, error)
	GetByID(ctx context.Context, id int64) (*domain.Room, error)

	AddMember(ctx context.Context, roomID, userID int64) error
	IsMember(ctx context.Context, roomID, userID int64) (bool, error)
	Leave(ctx context.Context, roomID, userID int64) error
	ListUser(ctx context.Context, roomID, userID int64) ([]domain.User, error)
}
