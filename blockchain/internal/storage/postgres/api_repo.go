package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when an off-chain record does not exist.
var ErrNotFound = errors.New("record not found")

// User represents a row in the off-chain users table.
type User struct {
	ID           string
	Username     string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
}

// IdempotencyRecord represents a row in the idempotency_keys table.
type IdempotencyRecord struct {
	Actor       string
	Key         string
	RequestHash string
	TxHash      string
	CreatedAt   time.Time
}

// FileRecord represents a row in the off-chain files table.
type FileRecord struct {
	SHA256     string
	FileName   string
	Mime       string
	SizeBytes  int64
	UploadedBy string
	CreatedAt  time.Time
}

// CitizenReportRecord represents a row in the off-chain citizen_reports table.
type CitizenReportRecord struct {
	ID          string
	ProjectID   string
	Category    string
	Description string
	Contact     *string
	PhotoSHA256 *string
	ContentHash string
	TxHash      *string
	CreatedAt   time.Time
}

// APIRepo implements off-chain PostgreSQL storage for the REST API gateway (Section 11.2).
type APIRepo struct {
	pool *pgxpool.Pool
}

// NewAPIRepo constructs an APIRepo backed by pool.
func NewAPIRepo(pool *pgxpool.Pool) *APIRepo {
	return &APIRepo{pool: pool}
}

// Ping verifies database connectivity for /readyz.
func (r *APIRepo) Ping(ctx context.Context) error {
	return r.pool.Ping(ctx)
}

// UpsertUser inserts or updates a seeded user by username.
func (r *APIRepo) UpsertUser(ctx context.Context, user User) error {
	const q = `
		INSERT INTO users (id, username, password_hash, role)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (username) DO UPDATE
		SET password_hash = EXCLUDED.password_hash,
		    role = EXCLUDED.role
	`
	if _, err := r.pool.Exec(ctx, q, user.ID, user.Username, user.PasswordHash, user.Role); err != nil {
		return fmt.Errorf("upsert user %q: %w", user.Username, err)
	}
	return nil
}

// GetUserByUsername retrieves a user by unique username.
func (r *APIRepo) GetUserByUsername(ctx context.Context, username string) (User, error) {
	const q = `
		SELECT id::text, username, password_hash, role, created_at
		FROM users
		WHERE username = $1
	`
	var u User
	err := r.pool.QueryRow(ctx, q, username).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, fmt.Errorf("get user %q: %w", username, err)
	}
	return u, nil
}

// GetIdempotencyKey fetches an existing idempotency record by (actor, key).
func (r *APIRepo) GetIdempotencyKey(ctx context.Context, actor, key string) (IdempotencyRecord, bool, error) {
	const q = `
		SELECT actor, key, request_hash, tx_hash, created_at
		FROM idempotency_keys
		WHERE actor = $1 AND key = $2
	`
	var rec IdempotencyRecord
	err := r.pool.QueryRow(ctx, q, actor, key).Scan(
		&rec.Actor,
		&rec.Key,
		&rec.RequestHash,
		&rec.TxHash,
		&rec.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IdempotencyRecord{}, false, nil
		}
		return IdempotencyRecord{}, false, fmt.Errorf("get idempotency key: %w", err)
	}
	return rec, true, nil
}

// InsertIdempotencyKey inserts rec if absent; returns (stored, created, err).
func (r *APIRepo) InsertIdempotencyKey(ctx context.Context, rec IdempotencyRecord) (IdempotencyRecord, bool, error) {
	const q = `
		INSERT INTO idempotency_keys (actor, key, request_hash, tx_hash)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (actor, key) DO NOTHING
	`
	tag, err := r.pool.Exec(ctx, q, rec.Actor, rec.Key, rec.RequestHash, rec.TxHash)
	if err != nil {
		return IdempotencyRecord{}, false, fmt.Errorf("insert idempotency key: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return rec, true, nil
	}
	existing, ok, err := r.GetIdempotencyKey(ctx, rec.Actor, rec.Key)
	if err != nil {
		return IdempotencyRecord{}, false, err
	}
	if !ok {
		return IdempotencyRecord{}, false, ErrNotFound
	}
	return existing, false, nil
}

// UpsertFile records content-addressed file metadata, ignoring duplicate sha256.
func (r *APIRepo) UpsertFile(ctx context.Context, f FileRecord) error {
	const q = `
		INSERT INTO files (sha256, file_name, mime, size_bytes, uploaded_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (sha256) DO NOTHING
	`
	if _, err := r.pool.Exec(ctx, q, f.SHA256, f.FileName, f.Mime, f.SizeBytes, f.UploadedBy); err != nil {
		return fmt.Errorf("upsert file %q: %w", f.SHA256, err)
	}
	return nil
}

// GetFileBySHA256 fetches off-chain file metadata by SHA-256 hex digest.
func (r *APIRepo) GetFileBySHA256(ctx context.Context, sha256Hex string) (FileRecord, error) {
	const q = `
		SELECT sha256, file_name, mime, size_bytes, uploaded_by, created_at
		FROM files
		WHERE sha256 = $1
	`
	var f FileRecord
	err := r.pool.QueryRow(ctx, q, sha256Hex).Scan(
		&f.SHA256,
		&f.FileName,
		&f.Mime,
		&f.SizeBytes,
		&f.UploadedBy,
		&f.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return FileRecord{}, ErrNotFound
		}
		return FileRecord{}, fmt.Errorf("get file %q: %w", sha256Hex, err)
	}
	return f, nil
}

// CreateCitizenReport stores an off-chain citizen report row (including optional PII contact).
func (r *APIRepo) CreateCitizenReport(ctx context.Context, rep CitizenReportRecord) error {
	const q = `
		INSERT INTO citizen_reports (id, project_id, category, description, contact, photo_sha256, content_hash, tx_hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.pool.Exec(
		ctx,
		q,
		rep.ID,
		rep.ProjectID,
		rep.Category,
		rep.Description,
		rep.Contact,
		rep.PhotoSHA256,
		rep.ContentHash,
		rep.TxHash,
	)
	if err != nil {
		return fmt.Errorf("create citizen report: %w", err)
	}
	return nil
}

// UpdateCitizenReportTxHash attaches the on-chain tx_hash to a stored citizen report.
func (r *APIRepo) UpdateCitizenReportTxHash(ctx context.Context, id, txHash string) error {
	const q = `UPDATE citizen_reports SET tx_hash = $2 WHERE id = $1`
	if _, err := r.pool.Exec(ctx, q, id, txHash); err != nil {
		return fmt.Errorf("update citizen report tx_hash: %w", err)
	}
	return nil
}

// ListCitizenReportsByProject returns paginated citizen reports for projectID ordered newest first.
func (r *APIRepo) ListCitizenReportsByProject(ctx context.Context, projectID string, limit, offset int) ([]CitizenReportRecord, error) {
	const q = `
		SELECT id::text, project_id, category, description, contact, photo_sha256, content_hash, tx_hash, created_at
		FROM citizen_reports
		WHERE project_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`
	rows, err := r.pool.Query(ctx, q, projectID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list citizen reports: %w", err)
	}
	defer rows.Close()

	out := []CitizenReportRecord{}
	for rows.Next() {
		var rec CitizenReportRecord
		if err := rows.Scan(
			&rec.ID,
			&rec.ProjectID,
			&rec.Category,
			&rec.Description,
			&rec.Contact,
			&rec.PhotoSHA256,
			&rec.ContentHash,
			&rec.TxHash,
			&rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan citizen report: %w", err)
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate citizen reports: %w", err)
	}
	return out, nil
}
