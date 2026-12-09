package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func expirePending(ctx context.Context, tx pgx.Tx, codeID string) error {
	rows, err := tx.Query(ctx, `UPDATE cv_download_grants SET state = 'expired'
		WHERE code_id = $1 AND state = 'pending' AND expires_at <= now()
		RETURNING language`, codeID)
	if err != nil {
		return err
	}

	var languages []string

	for rows.Next() {
		var lang string
		if err := rows.Scan(&lang); err != nil {
			rows.Close()
			return err
		}
		languages = append(languages, lang)
	}
	err = rows.Err()
	rows.Close()

	if err != nil {
		return err
	}

	if len(languages) == 0 {
		return nil
	}

	if _, err := tx.Exec(ctx, `UPDATE cv_codes SET reserved_count = reserved_count - $2,
		updated_at = now() WHERE id = $1`, codeID, len(languages)); err != nil {
		return err
	}

	for _, lang := range languages {
		if _, err := tx.Exec(ctx, `INSERT INTO cv_code_events (code_id, event_type, language)
			VALUES ($1, 'expired', $2)`, codeID, lang); err != nil {
			return err
		}
	}

	return nil
}

func commitReservationOutcome(ctx context.Context, tx pgx.Tx, outcome error) error {
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit CV reservation cleanup: %w", err)
	}

	return outcome
}

func (s *CVCodes) Reserve(ctx context.Context, codeID, captchaID, lang string, tokenDigest []byte, ttl time.Duration) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin CV reservation: %w", err)
	}
	defer tx.Rollback(ctx)

	var active bool
	var expiresAt *time.Time
	var maxDownloads *int
	var downloads int

	err = tx.QueryRow(ctx, `SELECT active, expires_at, max_downloads, download_count
		FROM cv_codes WHERE id = $1 FOR UPDATE`, codeID).
		Scan(&active, &expiresAt, &maxDownloads, &downloads)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCodeNotFound
	}
	if err != nil {
		return fmt.Errorf("lock CV code: %w", err)
	}
	if err := expirePending(ctx, tx, codeID); err != nil {
		return fmt.Errorf("expire CV reservations: %w", err)
	}

	var priorCodeID, priorLang, state string
	var priorDigest []byte
	var grantExpiry time.Time

	err = tx.QueryRow(ctx, `SELECT code_id, language, token_digest, state, expires_at
		FROM cv_download_grants WHERE captcha_id = $1`, captchaID).
		Scan(&priorCodeID, &priorLang, &priorDigest, &state, &grantExpiry)
	if err == nil {
		if priorCodeID != codeID || priorLang != lang || !bytes.Equal(priorDigest, tokenDigest) {
			return commitReservationOutcome(ctx, tx, ErrGrantConflict)
		}
		if state != "pending" || !grantExpiry.After(time.Now()) {
			return commitReservationOutcome(ctx, tx, ErrGrantExpired)
		}
		if !active {
			return commitReservationOutcome(ctx, tx, ErrCodeInactive)
		}
		if expiresAt != nil && !expiresAt.After(time.Now()) {
			return commitReservationOutcome(ctx, tx, ErrCodeExpired)
		}
		return tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("find prior CV reservation: %w", err)
	}
	if !active {
		return commitReservationOutcome(ctx, tx, ErrCodeInactive)
	}
	if expiresAt != nil && !expiresAt.After(time.Now()) {
		return commitReservationOutcome(ctx, tx, ErrCodeExpired)
	}

	var currentReserved int
	if err := tx.QueryRow(ctx, `SELECT reserved_count FROM cv_codes WHERE id = $1`, codeID).Scan(&currentReserved); err != nil {
		return fmt.Errorf("read CV reservation count: %w", err)
	}

	if maxDownloads != nil && downloads+currentReserved >= *maxDownloads {
		return commitReservationOutcome(ctx, tx, ErrCodeLimit)
	}

	_, err = tx.Exec(ctx, `INSERT INTO cv_download_grants
		(id, code_id, captcha_id, language, token_digest, state, expires_at)
		VALUES ($1, $2, $3, $4, $5, 'pending', $6)`,
		uuid.NewString(), codeID, captchaID, lang, tokenDigest, time.Now().Add(ttl))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrGrantConflict
		}
		return fmt.Errorf("insert CV reservation: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE cv_codes SET reserved_count = reserved_count + 1,
		updated_at = now() WHERE id = $1`, codeID); err != nil {
		return fmt.Errorf("count CV reservation: %w", err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO cv_code_events (code_id, event_type, language)
		VALUES ($1, 'reserved', $2)`, codeID, lang); err != nil {
		return fmt.Errorf("record CV reservation: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit CV reservation: %w", err)
	}

	return nil
}

func (s *CVCodes) Redeem(ctx context.Context, tokenDigest []byte, lang string) error {
	var codeID string
	err := s.pool.QueryRow(ctx, `SELECT code_id FROM cv_download_grants WHERE token_digest = $1`, tokenDigest).Scan(&codeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrGrantExpired
	}
	if err != nil {
		return fmt.Errorf("find CV grant: %w", err)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin CV redemption: %w", err)
	}
	defer tx.Rollback(ctx)
	var active bool
	var codeExpiry *time.Time
	if err := tx.QueryRow(ctx, `SELECT active, expires_at FROM cv_codes WHERE id = $1 FOR UPDATE`, codeID).
		Scan(&active, &codeExpiry); err != nil {
		return fmt.Errorf("lock CV code for redemption: %w", err)
	}
	var grantLang, state string
	var grantExpiry time.Time
	if err := tx.QueryRow(ctx, `SELECT language, state, expires_at FROM cv_download_grants
		WHERE token_digest = $1 FOR UPDATE`, tokenDigest).Scan(&grantLang, &state, &grantExpiry); err != nil {
		return fmt.Errorf("lock CV grant: %w", err)
	}
	if grantLang != lang {
		return ErrGrantLanguage
	}
	if state != "pending" {
		return ErrGrantExpired
	}
	if !grantExpiry.After(time.Now()) {
		if err := expirePending(ctx, tx, codeID); err != nil {
			return fmt.Errorf("expire CV grant: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit CV grant expiry: %w", err)
		}
		return ErrGrantExpired
	}
	if !active || (codeExpiry != nil && !codeExpiry.After(time.Now())) {
		if _, err := tx.Exec(ctx, `UPDATE cv_download_grants SET state = 'revoked'
			WHERE token_digest = $1`, tokenDigest); err != nil {
			return fmt.Errorf("revoke CV grant: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE cv_codes SET reserved_count = reserved_count - 1,
			updated_at = now() WHERE id = $1`, codeID); err != nil {
			return fmt.Errorf("release CV reservation: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO cv_code_events (code_id, event_type, language)
			VALUES ($1, 'revoked', $2)`, codeID, lang); err != nil {
			return fmt.Errorf("record CV grant revocation: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit CV grant revocation: %w", err)
		}
		return ErrGrantExpired
	}
	if _, err := tx.Exec(ctx, `UPDATE cv_download_grants SET state = 'redeemed', redeemed_at = now()
		WHERE token_digest = $1`, tokenDigest); err != nil {
		return fmt.Errorf("redeem CV grant: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE cv_codes SET download_count = download_count + 1,
		reserved_count = reserved_count - 1, updated_at = now() WHERE id = $1`, codeID); err != nil {
		return fmt.Errorf("count CV redemption: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO cv_code_events (code_id, event_type, language)
		VALUES ($1, 'redeemed', $2)`, codeID, lang); err != nil {
		return fmt.Errorf("record CV redemption: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit CV redemption: %w", err)
	}
	return nil
}

func (s *CVCodes) ExpirePending(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT code_id FROM cv_download_grants
		WHERE state = 'pending' AND expires_at <= now()`)
	if err != nil {
		return fmt.Errorf("find expired CV reservations: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.expireCodePending(ctx, id); err != nil {
			return fmt.Errorf("expire CV reservation for code: %w", err)
		}
	}
	return nil
}

func (s *CVCodes) expireCodePending(ctx context.Context, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id FROM cv_codes WHERE id = $1 FOR UPDATE`, id).Scan(&lockedID); err != nil {
		return err
	}
	if err := expirePending(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
