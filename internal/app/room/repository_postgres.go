package room

import (
	"chatService/internal/domain"
	"context"
	"database/sql"
	"fmt"

	"github.com/jmoiron/sqlx"
)

type pgRepo struct {
	db *sqlx.DB
}

func NewPostgresRepo(db *sqlx.DB) Repository {
	return &pgRepo{db: db}
}

func (p *pgRepo) Create(ctx context.Context, r *domain.Room) error {
	row := p.db.QueryRowxContext(ctx, "INSERT INTO rooms (name, is_private, created_by) VALUES ($1,$2,$3) RETURNING id, created_at", r.Name, r.IsPrivate, r.CreatedBy)
	var createdAt sql.NullTime
	if err := row.Scan(&r.ID, &createdAt); err != nil {
		return err
	}
	if createdAt.Valid {
		r.CreatedAt = createdAt.Time
	}
	return nil
}

func (p *pgRepo) List(ctx context.Context, limit, offset int) ([]domain.Room, error) {
	var rs []domain.Room
	err := p.db.SelectContext(ctx, &rs, "SELECT id, name, is_private, created_by, created_at FROM rooms ORDER BY created_at DESC LIMIT $1 OFFSET $2", limit, offset)
	return rs, err
}

func (p *pgRepo) ListUser(ctx context.Context, roomID, userID int64) ([]domain.User, error) {
	var ru []domain.User
	err := p.db.SelectContext(ctx, &ru, "SELECT u.id, u.display_name, u.username FROM room_members rm JOIN users u ON rm.user_id = u.id WHERE rm.room_id = $1", roomID)
	if err != nil {
		return nil, err
	}
	if len(ru) == 0 {
		return nil, fmt.Errorf("no users found in room %d", roomID)
	}
	return ru, err
}
func (p *pgRepo) GetByID(ctx context.Context, id int64) (*domain.Room, error) {
	var r domain.Room
	err := p.db.GetContext(ctx, &r, "SELECT id, name, is_private, created_by, created_at FROM rooms WHERE id=$1", id)
	if err != nil {
		return nil, err
	}
	return &r, err
}
func (p *pgRepo) AddMember(ctx context.Context, roomID, userID int64) error {
	// Use ON CONFLICT DO NOTHING to be idempotent
	res, err := p.db.ExecContext(ctx,
		"INSERT INTO room_members (room_id, user_id, joined_at) VALUES ($1, $2, now()) ON CONFLICT (room_id, user_id) DO NOTHING",
		roomID, userID)
	if err != nil {
		return err
	}
	// optionally check rows affected if you want to know if insert happened
	_ = res
	return nil
}
func (p *pgRepo) IsMember(ctx context.Context, roomID, userID int64) (bool, error) {
	var exists bool
	err := p.db.GetContext(ctx, &exists, "SELECT EXISTS(SELECT 1 FROM room_members WHERE room_id=$1 AND user_id=$2)", roomID, userID)
	if err != nil {
		return false, err
	}
	return exists, nil
}
func (p *pgRepo) Leave(ctx context.Context, roomID, userID int64) error {
	res, err := p.db.ExecContext(ctx,
		"DELETE FROM room_members WHERE room_id = $1 AND user_id = $2", roomID, userID)
	if err != nil {
		return err
	}
	_ = res
	return nil
}
