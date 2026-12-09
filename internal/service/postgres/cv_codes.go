package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AdrianJanczenia/adrianjanczenia.dev_content-service/internal/data"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrCodeExists    = errors.New("CV code already exists")
	ErrCodeNotFound  = errors.New("CV code not found")
	ErrCodeExpired   = errors.New("CV code expired")
	ErrCodeInactive  = errors.New("CV code inactive")
	ErrCodeLimit     = errors.New("CV code download limit reached")
	ErrGrantConflict = errors.New("CV grant belongs to another request")
	ErrGrantExpired  = errors.New("CV grant expired or used")
	ErrGrantLanguage = errors.New("CV grant language mismatch")
)

const codeColumns = `id, note, max_downloads, download_count, reserved_count, expires_at,
	active, created_at, updated_at, deactivated_at`

type NewCVCode struct {
	ID           string
	Digest       []byte
	Note         string
	MaxDownloads *int
	ExpiresAt    *time.Time
	ActorID      string
}

type CVCodes struct {
	pool *pgxpool.Pool
}

func NewCVCodes(pool *pgxpool.Pool) *CVCodes {
	return &CVCodes{pool: pool}
}

func (s *CVCodes) FindID(ctx context.Context, digest []byte) (string, error) {
	var id string

	err := s.pool.QueryRow(ctx, `SELECT id FROM cv_codes WHERE code_digest = $1`, digest).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find CV code: %w", err)
	}

	return id, nil
}

func scanCode(row pgx.Row) (data.CVCode, error) {
	var code data.CVCode

	err := row.Scan(&code.ID, &code.Note, &code.MaxDownloads, &code.DownloadCount,
		&code.ReservedCount, &code.ExpiresAt, &code.Active, &code.CreatedAt,
		&code.UpdatedAt, &code.DeactivatedAt)

	return code, err
}

func (s *CVCodes) Create(ctx context.Context, input NewCVCode) (data.CVCode, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return data.CVCode{}, fmt.Errorf("begin CV code creation: %w", err)
	}
	defer tx.Rollback(ctx)

	code, err := scanCode(tx.QueryRow(ctx, `INSERT INTO cv_codes
		(id, code_digest, note, max_downloads, expires_at, created_by)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+codeColumns,
		input.ID, input.Digest, input.Note, input.MaxDownloads, input.ExpiresAt, input.ActorID))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "cv_codes_code_digest_key" {
			return data.CVCode{}, ErrCodeExists
		}
		return data.CVCode{}, fmt.Errorf("insert CV code: %w", err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO cv_code_events (code_id, event_type, actor_id)
		VALUES ($1, 'created', $2)`, input.ID, input.ActorID); err != nil {
		return data.CVCode{}, fmt.Errorf("record CV code creation: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return data.CVCode{}, fmt.Errorf("commit CV code creation: %w", err)
	}

	return code, nil
}

func (s *CVCodes) List(ctx context.Context, limit, offset int, status string) ([]data.CVCode, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+codeColumns+` FROM cv_codes
		WHERE $3 = 'all'
		   OR ($3 = 'inactive' AND NOT active)
		   OR ($3 = 'expired' AND active AND expires_at <= now())
		   OR ($3 = 'used' AND active AND (expires_at IS NULL OR expires_at > now())
		       AND max_downloads IS NOT NULL AND download_count + reserved_count >= max_downloads)
		   OR ($3 = 'active' AND active AND (expires_at IS NULL OR expires_at > now())
		       AND (max_downloads IS NULL OR download_count + reserved_count < max_downloads))
		ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`, limit+1, offset, status)
	if err != nil {
		return nil, fmt.Errorf("list CV codes: %w", err)
	}
	defer rows.Close()

	codes := make([]data.CVCode, 0, limit+1)

	for rows.Next() {
		code, err := scanCode(rows)
		if err != nil {
			return nil, fmt.Errorf("read CV code: %w", err)
		}
		codes = append(codes, code)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate CV codes: %w", err)
	}

	return codes, nil
}

func (s *CVCodes) Deactivate(ctx context.Context, id, actorID string) (data.CVCode, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return data.CVCode{}, fmt.Errorf("begin CV code deactivation: %w", err)
	}
	defer tx.Rollback(ctx)

	var active bool

	if err := tx.QueryRow(ctx, `SELECT active FROM cv_codes WHERE id = $1 FOR UPDATE`, id).Scan(&active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return data.CVCode{}, ErrCodeNotFound
		}
		return data.CVCode{}, fmt.Errorf("load CV code: %w", err)
	}
	var code data.CVCode

	if active {
		revoked, err := tx.Exec(ctx, `UPDATE cv_download_grants SET state = 'revoked'
			WHERE code_id = $1 AND state = 'pending'`, id)
		if err != nil {
			return data.CVCode{}, fmt.Errorf("revoke pending CV grants: %w", err)
		}
		code, err = scanCode(tx.QueryRow(ctx, `UPDATE cv_codes SET active = false,
			reserved_count = reserved_count - $3, deactivated_at = now(), deactivated_by = $2, updated_at = now()
			WHERE id = $1 RETURNING `+codeColumns, id, actorID, revoked.RowsAffected()))
		if err != nil {
			return data.CVCode{}, fmt.Errorf("deactivate CV code: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO cv_code_events (code_id, event_type, actor_id)
			VALUES ($1, 'deactivated', $2)`, id, actorID); err != nil {
			return data.CVCode{}, fmt.Errorf("record CV code deactivation: %w", err)
		}
	} else {
		code, err = scanCode(tx.QueryRow(ctx, `SELECT `+codeColumns+` FROM cv_codes WHERE id = $1`, id))
		if err != nil {
			return data.CVCode{}, fmt.Errorf("read deactivated CV code: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return data.CVCode{}, fmt.Errorf("commit CV code deactivation: %w", err)
	}

	return code, nil
}

func (s *CVCodes) Events(ctx context.Context, id string, limit, offset int) ([]data.CVCodeEvent, error) {
	var exists bool

	if err := s.pool.QueryRow(ctx, `SELECT true FROM cv_codes WHERE id = $1`, id).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrCodeNotFound
		}
		return nil, fmt.Errorf("find CV code: %w", err)
	}

	rows, err := s.pool.Query(ctx, `SELECT id, event_type, actor_id::text, language, occurred_at
		FROM cv_code_events WHERE code_id = $1 ORDER BY occurred_at DESC, id DESC LIMIT $2 OFFSET $3`, id, limit+1, offset)
	if err != nil {
		return nil, fmt.Errorf("list CV code events: %w", err)
	}
	defer rows.Close()

	events := make([]data.CVCodeEvent, 0, limit+1)

	for rows.Next() {
		var event data.CVCodeEvent
		if err := rows.Scan(&event.ID, &event.EventType, &event.ActorID, &event.Language, &event.OccurredAt); err != nil {
			return nil, fmt.Errorf("read CV code event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate CV code events: %w", err)
	}

	return events, nil
}

func (s *CVCodes) CountEvents(ctx context.Context, id string) (int, error) {
	var total int

	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM cv_code_events WHERE code_id = $1`, id).Scan(&total); err != nil {
		return 0, fmt.Errorf("count CV code events: %w", err)
	}

	return total, nil
}
