package user

import (
	"chatService/internal/domain"
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

type pgUserRepository struct {
	db *sqlx.DB
}

func NewPostgresUserRepository(db *sqlx.DB) Repository {
	return &pgUserRepository{db: db}
}

func (r *pgUserRepository) GetByUserName(ctx context.Context, username string) (*domain.User, error) {
	var user domain.User
	query := "SELECT id, username, password_hash, display_name FROM users WHERE username=$1"
	err := r.db.GetContext(ctx, &user, query, username)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil // User not found
		}
		return nil, err
	}
	return &user, nil
}

func (r *pgUserRepository) CreateUser(ctx context.Context, user *domain.User) error {
	query := "INSERT INTO users (username, password_hash, display_name) VALUES ($1, $2, $3) RETURNING id,created_at"
	row := r.db.QueryRowContext(ctx, query, user.Username, user.PasswordHash, user.DisplayName)
	var created_at sql.NullTime
	if err := row.Scan(&user.ID, &created_at); err != nil {
		return err
	}
	if created_at.Valid {
		user.CreatedAt = created_at.Time
	}
	return nil
}

func (r *pgUserRepository) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	var user domain.User
	err := r.db.GetContext(ctx, &user, "SELECT id, username, password_hash, display_name, created_at FROM users WHERE id=$1", id)
	if err != nil {
		return nil, err
	}
	return &user, nil
}
