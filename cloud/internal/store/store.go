package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type SimilarityResult struct {
	FileID1    int32
	FileID2    int32
	Similarity float64
	ImagePath  string
}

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
		CREATE TABLE IF NOT EXISTS similarity_results (
			id         SERIAL PRIMARY KEY,
			file_id1   INT NOT NULL,
			file_id2   INT NOT NULL,
			similarity DOUBLE PRECISION NOT NULL,
			image_path TEXT NOT NULL
		)
	`)
	return err
}

func (s *Store) Close(ctx context.Context) {
	if s.conn != nil {
		s.conn.Close(ctx)
	}
}

func (s *Store) SaveResult(ctx context.Context, r SimilarityResult) error {
	_, err := s.conn.Exec(ctx,
		`INSERT INTO similarity_results (file_id1, file_id2, similarity, image_path) VALUES ($1, $2, $3, $4)`,
		r.FileID1, r.FileID2, r.Similarity, r.ImagePath,
	)
	return err
}

func (s *Store) GetResultsByFileID(ctx context.Context, fileID int32) ([]SimilarityResult, error) {
	rows, err := s.conn.Query(ctx,
		`SELECT file_id1, file_id2, similarity, image_path FROM similarity_results WHERE file_id1=$1 OR file_id2=$1`,
		fileID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SimilarityResult
	for rows.Next() {
		var r SimilarityResult
		if err := rows.Scan(&r.FileID1, &r.FileID2, &r.Similarity, &r.ImagePath); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

func (s *Store) ResultExists(ctx context.Context, id1, id2 int32) (bool, error) {
	var exists bool
	err := s.conn.QueryRow(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM similarity_results
			WHERE (file_id1=$1 AND file_id2=$2) OR (file_id1=$2 AND file_id2=$1)
		)`,
		id1, id2,
	).Scan(&exists)
	return exists, err
}
