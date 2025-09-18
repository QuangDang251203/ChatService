package message

import (
	"chatService/internal/domain"
	"context"
)

type Repository interface {
	Create(ctx context.Context, m *domain.Message) error
	History(ctx context.Context, roomID int64, limit int, cursorID int64) ([]domain.Message, error)
}
