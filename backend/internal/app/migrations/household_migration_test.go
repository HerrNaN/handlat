package migrations_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/herrnan/handlat/internal/app/recipe/db"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func checkRecipeOwners(t *testing.T, conn *sql.DB) {
	t.Helper()

	var count int
	require.NoError(t, conn.QueryRowContext(t.Context(), `
		SELECT count(*) FROM recipes r
		LEFT JOIN recipe_ownership o ON o.recipe_id = r.id
		WHERE o.recipe_id IS NULL
	`).Scan(&count))
	require.Zero(t, count, "recipes without an owner")
}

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
	checkRecipeOwners(t, conn)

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

func TestUpgradeLabsCookbooks(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "labs.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })

	goose.SetBaseFS(nil)
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.UpTo(conn, ".", 14))
	_, err = conn.ExecContext(ctx, `
		INSERT INTO users (id, name) VALUES (x'01', 'A'), (x'02', 'B'), (x'03', 'C');
		INSERT INTO recipe_collections (id, name) VALUES (7, 'Family'), (10, 'Desserts'), (42, NULL), (55, NULL);
		INSERT INTO cookbook_members (cookbook_id, user_id) VALUES
		    (7, x'01'), (7, x'02'), (10, x'01'), (42, x'01'), (42, x'03'), (55, x'01');
		INSERT INTO cookbook_invitations (token_hash, cookbook_id, expires_at) VALUES
		    (x'ab', 7, 12345), (x'cd', 55, 4102444800);
		INSERT INTO recipes (id, collection_id, name, portions, source) VALUES
		    ('cake', 7, 'Cake', 8, 'Family cookbook'), ('soup', 42, 'Soup', 2, NULL);
		INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
		    VALUES ('cake', 3, 'Milk', '01.20', 'dl');
	`)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(conn))
	checkRecipeOwners(t, conn)

	queries := db.New(conn)
	collections, err := queries.RecipeCollections(ctx, []byte{1})
	require.NoError(t, err)
	require.Len(t, collections, 3)

	for i, name := range []string{"Family", "Desserts", "Household 42"} {
		c := collections[i]
		require.NotNil(t, c.Name)
		require.Equal(t, name, *c.Name)
		require.Equal(t, "household", c.Kind)
		require.Zero(t, c.IsDefault)
	}

	for _, want := range []struct {
		userID       []byte
		collectionID int64
		recipeID     string
	}{
		{[]byte{2}, 7, "cake"},
		{[]byte{3}, 42, "soup"},
	} {
		shared, err := queries.RecipeCollections(ctx, want.userID)
		require.NoError(t, err)
		require.Len(t, shared, 1)
		require.Equal(t, want.collectionID, shared[0].ID)
		require.EqualValues(t, 1, shared[0].Shared)
		require.EqualValues(t, 1, shared[0].IsDefault)

		recipes, err := queries.ListRecipes(
			ctx,
			db.ListRecipesParams{RecipeCollectionID: want.collectionID, UserID: want.userID},
		)
		require.NoError(t, err)
		require.Len(t, recipes, 1)
		require.Equal(t, want.recipeID, recipes[0].ID)
		require.EqualValues(t, 1, recipes[0].Editable)
		require.Zero(t, recipes[0].Referenced)
	}

	var count int
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_collection_invitations").
			Scan(&count),
	)
	require.Equal(t, 1, count)
	require.NoError(t, conn.QueryRowContext(ctx, `
		SELECT count(*) FROM recipes r
		JOIN recipe_ingredients i ON i.recipe_id = r.id
		JOIN recipe_ownership o ON o.recipe_id = r.id
		JOIN households h ON h.id = o.household_id
		JOIN recipe_collection_invitations inv ON inv.recipe_collection_id = h.internal_collection_id
		WHERE r.id = 'cake' AND r.source = 'Family cookbook' AND r.portions = 8
		  AND i.position = 3 AND i.name = 'Milk' AND i.amount = '01.20' AND i.unit = 'dl'
		  AND inv.token_hash = x'ab' AND inv.expires_at = 12345
	`).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_collection_references").Scan(&count),
	)
	require.Zero(t, count)

	require.NoError(t, goose.DownTo(conn, ".", 14))
	require.NoError(t, conn.QueryRowContext(ctx, `
		SELECT count(*) FROM recipes r JOIN cookbook_members m ON m.cookbook_id = r.collection_id
		WHERE r.id = 'cake' AND r.collection_id = 7 AND r.source = 'Family cookbook'
	`).Scan(&count))
	require.Equal(t, 2, count)
}
