package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Store struct {
	config *Config
	conn   *pgx.Conn
}

func New(config *Config) *Store {
	return &Store{config: config}
}

func (s *Store) Open(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, s.config.DatabaseURL)
	if err != nil {
		return err
	}
	s.conn = conn
	return s.migrate(ctx)
}

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS files (
			id      SERIAL PRIMARY KEY,
			content TEXT NOT NULL
		)
	`)
	return err
}

func (s *Store) Close(ctx context.Context) {
	if s.conn != nil {
		s.conn.Close(ctx)
	}
}

func (s *Store) LoadFile(ctx context.Context, content string) (int32, error) {
	var id int32
	err := s.conn.QueryRow(ctx,
		`INSERT INTO files (content) VALUES ($1) RETURNING id`, content,
	).Scan(&id)
	return id, err
}

func (s *Store) IssueFile(ctx context.Context, id int32) (string, error) {
	var content string
	err := s.conn.QueryRow(ctx,
		`SELECT content FROM files WHERE id = $1`, id,
	).Scan(&content)
	return content, err
}
