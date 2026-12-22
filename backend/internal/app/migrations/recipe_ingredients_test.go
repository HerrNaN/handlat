package migrations_test

import (
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/pressly/goose/v3"
)

func requireRecipeMigrationOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestRecipeIngredientMigration(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "recipe-ingredients.sqlite"))
	requireRecipeMigrationOK(t, err)
	t.Cleanup(func() { requireRecipeMigrationOK(t, conn.Close()) })

	requireRecipeMigrationOK(t, migrations.Up(conn))
	requireRecipeMigrationOK(t, goose.DownTo(conn, ".", 6))

	_, err = conn.ExecContext(ctx, "INSERT INTO users (id, name) VALUES (x'01', 'Owner')")
	requireRecipeMigrationOK(t, err)
	requireRecipeMigrationOK(t, goose.UpTo(conn, ".", 9))

	var enabled bool

	err = conn.QueryRowContext(ctx, "SELECT recipes_enabled FROM users WHERE id = x'01'").
		Scan(&enabled)
	requireRecipeMigrationOK(t, err)

	if enabled {
		t.Fatal("recipes enabled by default for an existing user")
	}

	_, err = conn.ExecContext(ctx, `
		INSERT INTO lists (id, name, created_at, updated_at) VALUES ('groceries', 'Groceries', 1, 1);
		INSERT INTO list_members (list_id, user_id) VALUES ('groceries', x'01');
		INSERT INTO default_shopping_lists (user_id, list_id) VALUES (x'01', 'groceries');
		INSERT INTO recipe_collections (id, user_id) VALUES (1, x'01');
		INSERT INTO recipes (id, collection_id, name, portions) VALUES ('recipe', 1, 'Soup', 4);
		INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit) VALUES
		    ('recipe', 0, 'Stock', '9007199254740993.1234567890', 'ml'),
		    ('recipe', 100, 'Onions', '02', NULL),
		    ('recipe', 1, 'Basil', NULL, NULL),
		    ('recipe', 2, 'Pasta', NULL, 'pkt');
	`)
	requireRecipeMigrationOK(t, err)

	requireRecipeMigrationOK(t, migrations.Up(conn))

	var (
		source          sql.NullString
		cookbookID      int64
		members         int
		hasDefaultTable bool
	)
	requireRecipeMigrationOK(t, conn.QueryRowContext(ctx, `
		SELECT cookbook_id, (SELECT source FROM recipes WHERE id = 'recipe'),
		       (SELECT count(*) FROM cookbook_members WHERE cookbook_id = 1),
		       EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'default_cookbooks')
		FROM cookbook_members WHERE user_id = x'01' AND cookbook_id = 1
	`).Scan(&cookbookID, &source, &members, &hasDefaultTable))

	if source.Valid {
		t.Fatalf("legacy recipe has source %q", source.String)
	}

	if cookbookID != 1 || members != 1 || hasDefaultTable {
		t.Fatalf("migrated cookbook = %d, members = %d, default table = %v",
			cookbookID, members, hasDefaultTable)
	}

	checkShoppingListDefault := func() {
		t.Helper()

		var list string

		requireRecipeMigrationOK(t, conn.QueryRowContext(
			ctx,
			"SELECT list_id FROM default_shopping_lists WHERE user_id = x'01'",
		).Scan(&list))

		if list != "groceries" {
			t.Fatalf("default shopping list = %q, want groceries", list)
		}
	}
	checkShoppingListDefault()

	var (
		name     string
		portions int
	)
	requireRecipeMigrationOK(t, conn.QueryRowContext(ctx, `
  SELECT name, portions FROM recipes WHERE id = 'recipe' AND collection_id = ?
 `, cookbookID).Scan(&name, &portions))

	if name != "Soup" || portions != 4 {
		t.Fatalf("migrated recipe = %q (%d portions)", name, portions)
	}

	type ingredient struct {
		name         string
		amount, unit sql.NullString
	}

	want := []ingredient{
		{
			"Stock",
			sql.NullString{String: "9007199254740993.1234567890", Valid: true},
			sql.NullString{String: "ml", Valid: true},
		},
		{"Basil", sql.NullString{}, sql.NullString{}},
		{"Pasta", sql.NullString{}, sql.NullString{String: "pkt", Valid: true}},
		{"Onions", sql.NullString{String: "02", Valid: true}, sql.NullString{}},
	}

	checkIngredients := func() {
		t.Helper()

		rows, err := conn.QueryContext(ctx, `
			SELECT name, amount, unit FROM recipe_ingredients WHERE recipe_id = 'recipe' ORDER BY position
		`)

		requireRecipeMigrationOK(t, err)
		defer func() { requireRecipeMigrationOK(t, rows.Close()) }()

		var got []ingredient

		for rows.Next() {
			var item ingredient

			requireRecipeMigrationOK(t, rows.Scan(&item.name, &item.amount, &item.unit))
			got = append(got, item)
		}

		requireRecipeMigrationOK(t, rows.Err())

		if !slices.Equal(got, want) {
			t.Fatalf("stored ingredients = %+v, want %+v", got, want)
		}
	}
	checkIngredients()

	_, err = conn.ExecContext(ctx, `
		INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
		VALUES ('recipe', 4, 'Pepper', '1.5', 'cup')
	`)
	if err == nil || !strings.Contains(err.Error(), "recipe_ingredient_supported_unit") {
		t.Fatalf("expected unit constraint violation, got %v", err)
	}

	requireRecipeMigrationOK(t, goose.DownTo(conn, ".", 9))

	var owner []byte

	requireRecipeMigrationOK(t, conn.QueryRowContext(ctx, `
		SELECT c.user_id, r.name, r.portions
		FROM recipes r JOIN recipe_collections c ON c.id = r.collection_id
		WHERE r.id = 'recipe'
	`).Scan(&owner, &name, &portions))

	if !slices.Equal(owner, []byte{1}) || name != "Soup" || portions != 4 {
		t.Fatalf("rolled back recipe = %q (%d portions), owner %x", name, portions, owner)
	}

	checkIngredients()
	checkShoppingListDefault()
	requireRecipeMigrationOK(t, migrations.Up(conn))

	_, err = conn.ExecContext(ctx, "DELETE FROM recipes WHERE id = 'recipe'")
	requireRecipeMigrationOK(t, err)

	var count int

	err = conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_ingredients").Scan(&count)
	requireRecipeMigrationOK(t, err)

	if count != 0 {
		t.Fatalf("found %d ingredients after deleting the recipe", count)
	}
}
