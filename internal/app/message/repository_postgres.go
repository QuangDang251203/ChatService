package message

import (
	"chatService/internal/domain"
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

type pgRepo struct {
	db *sqlx.DB
}

func NewPostgresRepo(db *sqlx.DB) Repository {
	return &pgRepo{db: db}
}

func (p *pgRepo) Create(ctx context.Context, m *domain.Message) error {
	row := p.db.QueryRowContext(ctx, "INSERT INTO messages (room_id, user_id, content) VALUES ($1, $2, $3) RETURNING id, created_at", m.RoomID, m.UserID, m.Content)
	var createdAt sql.NullTime
	if err := row.Scan(&m.ID, &createdAt); err != nil {
		return err
	}
	if createdAt.Valid {
		m.CreatedAt = createdAt.Time
	}
	return nil
}

func (p *pgRepo) History(ctx context.Context, roomID int64, limit int, cursorID int64) ([]domain.Message, error) {
	var rows []domain.Message
	var err error
	if cursorID == 0 {
		err = p.db.SelectContext(ctx, &rows, "SELECT id, room_id, user_id, content, created_at FROM messages WHERE room_id = $1 ORDER BY created_at DESC LIMIT $2", roomID, limit)
	} else {
		err = p.db.SelectContext(ctx, &rows, "SELECT id, room_id, user_id, content, created_at FROM messages WHERE room_id = $1 AND id < $2 ORDER BY created_at DESC LIMIT $3", roomID, cursorID, limit)
	}
	return rows, err
}
