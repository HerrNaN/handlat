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

func TestUpgradeSharedRecipes(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "labs.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))
	require.NoError(t, goose.DownTo(conn, ".", 14))
	_, err = conn.ExecContext(ctx, `
 INSERT INTO users (id,name,recipes_enabled) VALUES (x'01','A',1),(x'02','B',1);
 INSERT INTO recipe_collections VALUES (2,'Desserts'),(5,NULL),(9,'Family');
 INSERT INTO cookbook_members VALUES (2,x'01'),(5,x'01'),(5,x'02'),(9,x'01'),(9,x'02');
 INSERT INTO recipes SELECT 'id'||id,id,'Name'||id,4,'Book '||id FROM recipe_collections;
 INSERT INTO recipe_ingredients SELECT id,5,'Milk','01.234567890','dl' FROM recipes;
 INSERT INTO recipe_ingredients SELECT id,0,'Eggs','2','st' FROM recipes;
 `)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(conn))

	var count int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM recipes").Scan(&count))
	require.Equal(t, 3, count)

	queries := db.New(conn)
	for _, user := range [][]byte{{1}, {2}} {
		collections, err := queries.RecipeCollections(ctx, user)
		require.NoError(t, err)
		require.Equal(t, "household", collections[0].Kind)

		var soloID int64

		for _, item := range collections {
			if item.Kind == "household" && item.Shared == 0 {
				require.EqualValues(t, 1, item.IsDefault)
				soloID = item.ID
			}

			if user[0] == 2 {
				require.Zero(t, item.IsDefault)
			}
		}

		require.Equal(t, user[0] == 1, soloID != 0)

		for _, id := range []string{"2", "5", "9"} {
			rows, err := queries.GetRecipe(ctx, db.GetRecipeParams{ID: "id" + id, UserID: user})
			require.NoError(t, err)
			require.Len(t, rows, 2)
			require.Equal(t, "Name"+id, rows[0].Name)
			require.EqualValues(t, 4, rows[0].Portions)
			require.Equal(t, "Book "+id, *rows[0].Source)
			require.Equal(t, "Eggs", *rows[0].IngredientName)
			require.Equal(t, "2", *rows[0].Amount)
			require.Equal(t, "st", *rows[0].Unit)
			require.Equal(t, "Milk", *rows[1].IngredientName)
			require.Equal(t, "01.234567890", *rows[1].Amount)
			require.Equal(t, "dl", *rows[1].Unit)

			if id == "2" && user[0] == 2 {
				require.Zero(t, rows[0].Editable)
				continue
			}

			require.EqualValues(t, 1, rows[0].Editable)
			require.Equal(t, id == "2", rows[0].OwnerID == soloID)
			require.NoError(t, conn.QueryRowContext(ctx, `
    SELECT count(*) FROM recipe_collection_references ref JOIN recipe_collection_members m USING (recipe_collection_id)
    WHERE m.user_id=? AND ref.recipe_collection_id=? AND ref.recipe_id=?`, user, id, "id"+id).Scan(&count))
			require.Equal(t, 1, count)
		}
	}

	_, err = conn.ExecContext(ctx, "DELETE FROM recipe_collections WHERE id IN (2,5,9)")
	require.NoError(t, err)
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_ingredients").Scan(&count),
	)
	require.Equal(t, 6, count)
}

func TestUpgradePersonalCollections(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "preview.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))
	require.NoError(t, goose.DownTo(conn, ".", 15))
	_, err = conn.ExecContext(ctx, `
 INSERT INTO users (id,name) VALUES (x'01','A'),(x'02','B'),(x'03','C');
 INSERT INTO recipes(id,owner_id,name,portions) SELECT 'a',id,'Soup',4 FROM recipe_owners WHERE user_id=x'01';
 INSERT INTO recipe_collection_references SELECT id,'a' FROM recipe_owners WHERE user_id=x'02';
 `)
	require.NoError(t, err)
	require.NoError(t, migrations.Up(conn))

	queries := db.New(conn)
	for _, user := range [][]byte{{1}, {2}, {3}} {
		collections, err := queries.RecipeCollections(ctx, user)
		require.NoError(t, err)

		if user[0] == 3 {
			require.Empty(t, collections)
			continue
		}

		require.Len(t, collections, 1)
		home := collections[0]
		require.Equal(t, "household", home.Kind)
		require.EqualValues(t, 1, home.IsDefault)
		rows, err := queries.ListRecipes(
			ctx,
			db.ListRecipesParams{UserID: user, RecipeCollectionID: home.ID},
		)
		require.NoError(t, err)
		require.Len(t, rows, 1)
		require.Equal(t, "Soup", rows[0].Name)
		require.Equal(t, user[0] == 1, rows[0].Editable == 1)
	}
}
