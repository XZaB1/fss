package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/XZaB1/fss/internal/models"
)


var ErrNotFound = errors.New("file not found")


type FileRepository interface {
	List(ctx context.Context) ([]models.FileMeta, error)
	Create(ctx context.Context, meta *models.FileMeta) error
	GetByID(ctx context.Context, id int64) (*models.FileMeta, error)
	DeleteByIDs(ctx context.Context, ids []int64) ([]int64, error)
}


type PgFileRepository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *PgFileRepository {
	return &PgFileRepository{pool: pool}
}


func (r *PgFileRepository) List(ctx context.Context) ([]models.FileMeta, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, original_file_name, stored_file_name, file_size, mime_type, upload_date
		FROM file_metadata
		ORDER BY upload_date DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	defer rows.Close()

	var result []models.FileMeta
	for rows.Next() {
		var m models.FileMeta
		if err := rows.Scan(
			&m.ID, &m.OriginalFileName, &m.StoredFileName,
			&m.FileSize, &m.MimeType, &m.UploadDate,
		); err != nil {
			return nil, fmt.Errorf("scan file: %w", err)
		}
		result = append(result, m)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate files: %w", err)
	}

	return result, nil
}


func (r *PgFileRepository) Create(ctx context.Context, meta *models.FileMeta) error {
	err := r.pool.QueryRow(ctx, `
		INSERT INTO file_metadata (original_file_name, stored_file_name, file_size, mime_type)
		VALUES ($1, $2, $3, $4)
		RETURNING id, upload_date
	`,
		meta.OriginalFileName, meta.StoredFileName, meta.FileSize, meta.MimeType,
	).Scan(&meta.ID, &meta.UploadDate)

	if err != nil {
		return fmt.Errorf("insert file meta: %w", err)
	}
	return nil
}

func (r *PgFileRepository) GetByID(ctx context.Context, id int64) (*models.FileMeta, error) {
	var m models.FileMeta
	err := r.pool.QueryRow(ctx, `
		SELECT id, original_file_name, stored_file_name, file_size, mime_type, upload_date
		FROM file_metadata
		WHERE id = $1
	`, id).Scan(
		&m.ID, &m.OriginalFileName, &m.StoredFileName,
		&m.FileSize, &m.MimeType, &m.UploadDate,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get file by id: %w", err)
	}
	return &m, nil
}

func (r *PgFileRepository) DeleteByIDs(ctx context.Context, ids []int64) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `
		DELETE FROM file_metadata
		WHERE id = ANY($1)
		RETURNING id
	`, ids)
	if err != nil {
		return nil, fmt.Errorf("delete files: %w", err)
	}
	defer rows.Close()

	var deleted []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan deleted id: %w", err)
		}
		deleted = append(deleted, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deleted: %w", err)
	}

	return deleted, nil
}