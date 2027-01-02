package migrations_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountRecoveryPreservesPasskeysAndData(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "recovery.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))
	require.NoError(t, goose.DownTo(conn, ".", 11))

	_, err = conn.ExecContext(ctx, `
		INSERT INTO users (id, name) VALUES (x'01', 'Owner');
		INSERT INTO credentials (id, user_id, data) VALUES (x'10', x'01', '{"old":true}');
		INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (x'12', x'01', unixepoch() + 3600);
		INSERT INTO lists (id, name, created_at, updated_at) VALUES ('groceries', 'Groceries', 1, 1);
		INSERT INTO list_members (list_id, user_id) VALUES ('groceries', x'01');
	`)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(conn))

	var (
		data    string
		created sql.NullInt64
	)
	require.NoError(t, conn.QueryRowContext(ctx, `
		SELECT data, created_at FROM credentials WHERE id = x'10' AND user_id = x'01'
	`).Scan(&data, &created))
	assert.JSONEq(t, `{"old":true}`, data)
	assert.False(t, created.Valid)

	var name string

	require.NoError(t, conn.QueryRowContext(ctx, `
		SELECT lists.name FROM lists
		JOIN list_members ON list_members.list_id = lists.id
		JOIN sessions ON sessions.user_id = list_members.user_id
		WHERE sessions.token_hash = x'12'
	`).Scan(&name))
	assert.Equal(t, "Groceries", name)

	_, err = conn.ExecContext(
		ctx,
		`INSERT INTO credentials (id, user_id, data) VALUES (x'11', x'01', '{}')`,
	)
	require.NoError(t, err)
	require.Error(
		t,
		goose.DownTo(conn, ".", 11),
		"rollback must preserve accounts with multiple passkeys",
	)

	var count int

	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM credentials").Scan(&count))
	assert.Equal(t, 2, count)
}
