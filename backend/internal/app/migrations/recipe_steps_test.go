package migrations_test

import (
	"path/filepath"
	"testing"

	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/pressly/goose/v3"
)

func TestRecipeStepsMigration(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "recipe-steps.sqlite"))
	requireRecipeMigrationOK(t, err)
	t.Cleanup(func() { requireRecipeMigrationOK(t, conn.Close()) })
	requireRecipeMigrationOK(t, migrations.Up(conn))
	requireRecipeMigrationOK(t, goose.DownTo(conn, ".", 14))

	_, err = conn.ExecContext(ctx, `
		INSERT INTO users (id, name) VALUES (x'01', 'Owner');
		INSERT INTO recipe_collections (id, name) VALUES (1, 'Family recipes');
		INSERT INTO cookbook_members (cookbook_id, user_id) VALUES (1, x'01');
		INSERT INTO recipes (id, collection_id, name, portions, source)
		VALUES ('soup', 1, 'Soup', 4, 'Family cookbook');
		INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
		VALUES ('soup', 0, 'Stock', '3.5', 'dl');
	`)
	requireRecipeMigrationOK(t, err)
	requireRecipeMigrationOK(t, migrations.Up(conn))

	checkOriginal := func() {
		t.Helper()

		var name, ingredient, amount, unit, source string

		requireRecipeMigrationOK(t, conn.QueryRowContext(ctx, `
			SELECT r.name, i.name, i.amount, i.unit, r.source FROM recipes r
			JOIN recipe_ingredients i ON i.recipe_id = r.id
			JOIN cookbook_members m ON m.cookbook_id = r.collection_id
			WHERE r.id = 'soup' AND m.user_id = x'01' AND r.portions = 4 AND i.position = 0
		`).Scan(&name, &ingredient, &amount, &unit, &source))

		if name != "Soup" || ingredient != "Stock" || amount != "3.5" || unit != "dl" {
			t.Fatalf("unexpected stored recipe %q with %q %q %q", name, ingredient, amount, unit)
		}

		if source != "Family cookbook" {
			t.Fatalf("unexpected stored recipe source %q", source)
		}
	}
	checkOriginal()

	var count int

	requireRecipeMigrationOK(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_steps").Scan(&count),
	)

	if count != 0 {
		t.Fatalf("migration added %d steps to an existing recipe", count)
	}

	_, err = conn.ExecContext(
		ctx,
		"INSERT INTO recipe_steps VALUES ('soup', 'step', 0, 'Warm the stock.')",
	)
	requireRecipeMigrationOK(t, err)
	requireRecipeMigrationOK(t, goose.DownTo(conn, ".", 14))
	checkOriginal()
}
