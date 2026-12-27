package migrations_test

import (
	"path/filepath"
	"testing"

	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/herrnan/handlat/internal/app/recipe/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestUpgradePersonalRecipes(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "personal.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	goose.SetBaseFS(nil)
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.UpTo(conn, ".", 9))
	_, err = conn.ExecContext(ctx, `
		INSERT INTO users (id, name) VALUES (x'01', 'A'), (x'02', 'B'), (x'03', 'C'), (x'04', 'D');
		INSERT INTO recipe_collections (id, user_id) VALUES (42, x'01'), (7, x'02'), (15, x'03');
		INSERT INTO recipes (id, collection_id, name, portions) VALUES
		    ('soup', 42, 'Soup', 4), ('bread', 42, 'Bread', 1), ('cake', 7, 'Cake', 8);
	`)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(conn))

	queries := db.New(conn)
	for _, want := range []struct {
		userID       []byte
		collectionID int64
		recipeIDs    []string
	}{
		{[]byte{1}, 42, []string{"bread", "soup"}},
		{[]byte{2}, 7, []string{"cake"}},
	} {
		collections, err := queries.RecipeCollections(ctx, want.userID)
		require.NoError(t, err)
		require.Len(t, collections, 1)
		c := collections[0]
		require.Equal(t, want.collectionID, c.ID)
		require.NotNil(t, c.Name)
		require.Equal(t, "My Recipes", *c.Name)
		require.Equal(t, "household", c.Kind)
		require.NotNil(t, c.HouseholdID)
		require.EqualValues(t, 1, c.IsDefault)
		require.Zero(t, c.Shared)

		recipes, err := queries.ListRecipes(
			ctx,
			db.ListRecipesParams{RecipeCollectionID: c.ID, UserID: want.userID},
		)
		require.NoError(t, err)
		require.Len(t, recipes, len(want.recipeIDs))

		for i, r := range recipes {
			require.Equal(t, want.recipeIDs[i], r.ID)
			require.Equal(t, *c.HouseholdID, r.HouseholdID)
			require.EqualValues(t, 1, r.Editable)
			require.Zero(t, r.Referenced)
		}
	}

	for _, user := range [][]byte{{3}, {4}} {
		collections, err := queries.RecipeCollections(ctx, user)
		require.NoError(t, err)
		require.Empty(t, collections)
	}

	var count int
	for query, want := range map[string]int{
		"SELECT count(*) FROM recipe_collections":           2,
		"SELECT count(*) FROM households":                   2,
		"SELECT count(*) FROM recipe_collection_members":    0,
		"SELECT count(*) FROM recipe_collection_references": 0,
		"SELECT count(*) FROM pragma_foreign_key_check":     0,
	} {
		require.NoError(t, conn.QueryRowContext(ctx, query).Scan(&count))
		require.Equal(t, want, count, query)
	}
}

func TestRollbackRejectsSharedHousehold(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "shared.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))
	_, err = conn.ExecContext(ctx, `
		INSERT INTO users (id, name) VALUES (x'01', 'A'), (x'02', 'B');
		INSERT INTO recipe_collections (id, name) VALUES (7, 'My Recipes');
		INSERT INTO households (id, internal_collection_id) VALUES (1, 7);
		INSERT INTO household_members (household_id, user_id) VALUES (1, x'01'), (1, x'02');
		INSERT INTO recipes (id, household_id, name, portions) VALUES ('cake', 1, 'Cake', 8);
	`)
	require.NoError(t, err)
	require.ErrorContains(t, goose.DownTo(conn, ".", 9), "UNIQUE constraint failed")

	var count int
	require.NoError(t, conn.QueryRowContext(ctx, `
		SELECT count(*) FROM recipes JOIN household_members USING (household_id) WHERE id = 'cake'
	`).Scan(&count))
	require.Equal(t, 2, count)
}
