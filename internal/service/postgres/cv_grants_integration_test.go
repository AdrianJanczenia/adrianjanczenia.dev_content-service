//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testCVCodes(t *testing.T) *CVCodes {
	t.Helper()
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := "cv_test_" + uuid.NewString()[:8]
	name := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Errorf("remove isolated test schema: %v", err)
		}
	})
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.MaxConns = 20
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, "SET search_path TO "+name)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return NewCVCodes(pool)
}

func createTestCode(t *testing.T, codes *CVCodes, limit *int, expiry *time.Time) string {
	t.Helper()
	id := uuid.NewString()
	digest := sha256.Sum256([]byte(id))
	_, err := codes.Create(context.Background(), NewCVCode{
		ID: id, Digest: digest[:], Note: "test", MaxDownloads: limit,
		ExpiresAt: expiry, ActorID: uuid.NewString(),
	})
	if err != nil {
		t.Fatal(err)
	}
	found, err := codes.FindID(context.Background(), digest[:])
	if err != nil || found != id {
		t.Fatalf("find code = %q, %v", found, err)
	}
	return id
}

func grantDigest(label string) []byte {
	digest := sha256.Sum256([]byte(label))
	return digest[:]
}

func readCounts(t *testing.T, codes *CVCodes, id string) (int, int) {
	t.Helper()
	var downloaded, reserved int
	err := codes.pool.QueryRow(context.Background(), `SELECT download_count, reserved_count FROM cv_codes WHERE id = $1`, id).
		Scan(&downloaded, &reserved)
	if err != nil {
		t.Fatal(err)
	}
	return downloaded, reserved
}

func TestCVGrantLimitAndIdempotency(t *testing.T) {
	codes := testCVCodes(t)
	limit := 2
	id := createTestCode(t, codes, &limit, nil)
	ctx := context.Background()
	const workers = 12
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results <- codes.Reserve(ctx, id, fmt.Sprintf("captcha-%d", i), "pl", grantDigest(fmt.Sprintf("token-%d", i)), time.Minute)
		}(i)
	}
	wg.Wait()
	close(results)
	success, limited := 0, 0
	for err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrCodeLimit):
			limited++
		default:
			t.Fatalf("reserve: %v", err)
		}
	}
	if success != 2 || limited != workers-2 {
		t.Fatalf("success=%d limited=%d", success, limited)
	}
	downloaded, reserved := readCounts(t, codes, id)
	if downloaded != 0 || reserved != 2 {
		t.Fatalf("counts after reservation = %d/%d", downloaded, reserved)
	}
	var captchaID string
	var digest []byte
	if err := codes.pool.QueryRow(ctx, `SELECT captcha_id, token_digest FROM cv_download_grants
		WHERE code_id = $1 LIMIT 1`, id).Scan(&captchaID, &digest); err != nil {
		t.Fatal(err)
	}
	if err := codes.Reserve(ctx, id, captchaID, "pl", digest, time.Minute); err != nil {
		t.Fatalf("idempotent reservation: %v", err)
	}
	if err := codes.Reserve(ctx, id, captchaID, "pl", grantDigest("different"), time.Minute); !errors.Is(err, ErrGrantConflict) {
		t.Fatalf("changed token for same CAPTCHA: %v", err)
	}
	if err := codes.Redeem(ctx, digest, "en"); !errors.Is(err, ErrGrantLanguage) {
		t.Fatalf("wrong language: %v", err)
	}
	if err := codes.Redeem(ctx, digest, "pl"); err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if err := codes.Redeem(ctx, digest, "pl"); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("second redemption: %v", err)
	}
	downloaded, reserved = readCounts(t, codes, id)
	if downloaded != 1 || reserved != 1 {
		t.Fatalf("counts after redemption = %d/%d", downloaded, reserved)
	}
	if err := codes.Reserve(ctx, id, "extra", "pl", grantDigest("extra"), time.Minute); !errors.Is(err, ErrCodeLimit) {
		t.Fatalf("third reservation after one redemption: %v", err)
	}
}

func TestCVGrantExpiryAndDeactivation(t *testing.T) {
	codes := testCVCodes(t)
	limit := 1
	id := createTestCode(t, codes, &limit, nil)
	ctx := context.Background()
	first := grantDigest("first")
	if err := codes.Reserve(ctx, id, "captcha-first", "en", first, 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if err := codes.Reserve(ctx, id, "captcha-second", "en", grantDigest("second"), time.Minute); err != nil {
		t.Fatalf("expired reservation did not release limit: %v", err)
	}
	if err := codes.Redeem(ctx, first, "en"); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("expired token: %v", err)
	}
	_, reserved := readCounts(t, codes, id)
	if reserved != 1 {
		t.Fatalf("reserved after expiry = %d", reserved)
	}
	if _, err := codes.Deactivate(ctx, id, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	if err := codes.Redeem(ctx, grantDigest("second"), "en"); !errors.Is(err, ErrGrantExpired) {
		t.Fatalf("deactivated token: %v", err)
	}
	if err := codes.Reserve(ctx, id, "captcha-third", "en", grantDigest("third"), time.Minute); !errors.Is(err, ErrCodeInactive) {
		t.Fatalf("deactivated code: %v", err)
	}
	_, reserved = readCounts(t, codes, id)
	if reserved != 0 {
		t.Fatalf("reserved after deactivation = %d", reserved)
	}
}

func TestCVGrantUnlimitedAndCodeExpiry(t *testing.T) {
	codes := testCVCodes(t)
	ctx := context.Background()
	id := createTestCode(t, codes, nil, nil)
	for i := range 5 {
		label := fmt.Sprintf("unlimited-%d", i)
		if err := codes.Reserve(ctx, id, label, "pl", grantDigest(label), time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	_, reserved := readCounts(t, codes, id)
	if reserved != 5 {
		t.Fatalf("unlimited code reserved = %d", reserved)
	}
	past := time.Now().Add(-time.Minute)
	expiredID := createTestCode(t, codes, nil, &past)
	if err := codes.Reserve(ctx, expiredID, "expired", "pl", grantDigest("expired"), time.Minute); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("expired code reservation: %v", err)
	}
}
