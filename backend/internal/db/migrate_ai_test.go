//go:build integration

package db

import (
	"context"
	"os"
	"testing"
)

func TestAIMigrationOnEmptyExtension(t *testing.T) {
	url := os.Getenv("AI_TEST_DATABASE_URL")
	if url == "" {
		url = "postgres://jessdy@127.0.0.1:5432/media_hub_agent_test?sslmode=disable"
	}
	if err := Migrate(url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name='ai_models'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("ai_models missing")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name='accounts'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("existing accounts table must remain")
	}
}
