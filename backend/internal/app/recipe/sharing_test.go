package recipe_test

import (
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/herrnan/handlat/internal/app/recipe"
	"github.com/stretchr/testify/require"
)

func TestManageRecipe(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "sharing.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))
	owner := createSession(t, conn, "owner")
	guest := createSession(t, conn, "guest")
	outsider := createSession(t, conn, "outsider")
	reader := createSession(t, conn, "reader")
	authentication, err := auth.New(conn, "localhost", "http://localhost", slog.Default())
	require.NoError(t, err)

	mux := http.NewServeMux()
	recipe.New(conn, slog.Default()).Register(mux, authentication.RequireSession)
	request := requests(t, mux)
	_, err = conn.ExecContext(ctx, `
 UPDATE users SET recipes_enabled=1;
 INSERT INTO recipe_collections(id,name) VALUES (1,'Solo'),(2,'Guest'),(10,'Home'),(11,'Friends'),(12,'Other'),(20,'Old');
 INSERT INTO households(id,internal_collection_id) VALUES (1,1),(2,2),(10,10),(12,12),(13,20);
 INSERT INTO household_members VALUES (1,?1),(2,?2),(10,?1),(10,?2),(12,?3),(13,?1);
 INSERT INTO recipe_collection_members VALUES (11,?2),(11,?3);
 INSERT INTO household_defaults(user_id,household_id) VALUES (?1,1),(?2,2),(?3,12);
 `, []byte("owner"), []byte("guest"), []byte("outsider"))
	require.NoError(t, err)

	const (
		id       = "68a96b78-b9c6-4fee-a942-8f5184d78b50"
		copyID   = "53ee1a5f-2fe0-4640-b15e-cee8f340683c"
		path     = "/recipes/" + id
		copyPath = "/recipes/" + copyID
		home     = "/recipe-collections/10"
		friends  = "/recipe-collections/11"
		ref      = "/references/" + id
		draft    = `{"name":"Soup","source":"Book","portions":4,"ingredients":[{"name":"Milk","amount":"2.75","unit":"dl"},{"name":"Salt"}]}`
		copyBody = `{"id":"` + copyID + `","copyFrom":"` + id + `","recipeCollectionId":"11"}`
	)
	request(owner, http.MethodPost, "/recipes", `{"id":"`+id+`",`+draft[1:], http.StatusCreated)
	request(owner, http.MethodPut, friends+ref, "", http.StatusNotFound)
	request(guest, http.MethodPut, friends+ref, "", http.StatusNoContent)
	request(guest, http.MethodPut, friends+ref, "", http.StatusNoContent)
	request(owner, http.MethodDelete, friends+ref, "", http.StatusNotFound)
	require.Equal(
		t,
		1,
		strings.Count(request(guest, http.MethodGet, friends, "", http.StatusOK), id),
	)
	request(outsider, http.MethodPut, path, draft, http.StatusNotFound)
	request(outsider, http.MethodDelete, friends+ref, "", http.StatusNoContent)
	require.NotContains(t, request(guest, http.MethodGet, friends, "", http.StatusOK), id)
	request(owner, http.MethodGet, path, "", http.StatusOK)
	request(reader, http.MethodPost, "/recipes", copyBody, http.StatusConflict)
	request(owner, http.MethodPost, "/recipes", copyBody, http.StatusNotFound)
	request(owner, http.MethodGet, copyPath, "", http.StatusNotFound)

	var copies int
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipes WHERE id = ?", copyID).
			Scan(&copies),
	)
	require.Zero(t, copies)

	request(guest, http.MethodPost, "/recipes", copyBody, http.StatusCreated)
	retry := strings.Replace(copyBody, `"11"`, `"10"`, 1)
	request(guest, http.MethodPost, "/recipes", retry, http.StatusCreated)
	require.NotContains(t, request(guest, http.MethodGet, home, "", http.StatusOK), copyID)
	require.Contains(t, request(guest, http.MethodGet, friends, "", http.StatusOK), copyID)
	request(guest, http.MethodPut, friends+ref, "", http.StatusNoContent)
	request(guest, http.MethodPut, home+ref, "", http.StatusNoContent)
	request(guest, http.MethodPut, path+"/owner/10", "", http.StatusNotFound)
	request(owner, http.MethodPut, path+"/owner/1", "", http.StatusNotFound)
	request(owner, http.MethodPut, path+"/owner/11", "", http.StatusNotFound)
	request(owner, http.MethodPut, path+"/owner/12", "", http.StatusNotFound)

	// A pending transfer must not target a replacement household after deletion.
	request(owner, http.MethodDelete, "/recipe-collections/20", "", http.StatusNoContent)
	request(
		owner,
		http.MethodPost,
		"/recipe-collections",
		`{"household":true,"name":"New"}`,
		http.StatusCreated,
	)
	request(owner, http.MethodPut, path+"/owner/13", "", http.StatusNotFound)
	require.Contains(t, request(owner, http.MethodGet, path, "", http.StatusOK), `"ownerId":"1"`)

	request(owner, http.MethodPut, path+"/owner/10", "", http.StatusNoContent)
	request(guest, http.MethodPut, path+"/owner/12", "", http.StatusNotFound)

	var householdID int64
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT household_id FROM recipe_ownership WHERE recipe_id = ?", id).
			Scan(&householdID),
	)
	require.EqualValues(t, 10, householdID)
	require.NotContains(
		t,
		request(owner, http.MethodGet, "/recipe-collections/1", "", http.StatusOK),
		id,
	)
	require.NotContains(t, request(guest, http.MethodGet, home, "", http.StatusOK), "referenced")
	request(guest, http.MethodPut, path, strings.Replace(draft, "Soup", "Stew", 1), http.StatusOK)
	require.JSONEq(
		t,
		`{"id":"`+copyID+`","ownerId":"2",`+draft[1:],
		request(guest, http.MethodGet, copyPath, "", http.StatusOK),
	)
	owned := request(guest, http.MethodGet, friends, "", http.StatusOK)
	require.Contains(t, owned, `"ownerId":"10"`)
	require.Contains(t, owned, `"ownerId":"2"`)

	shared := request(outsider, http.MethodGet, friends, "", http.StatusOK)
	require.Contains(t, shared, "Stew")
	require.NotContains(t, shared, "ownerId")
	request(outsider, http.MethodPut, path, draft, http.StatusNotFound)
	request(guest, http.MethodDelete, copyPath, "", http.StatusNoContent)
	require.NotContains(t, request(guest, http.MethodGet, friends, "", http.StatusOK), copyID)
	request(owner, http.MethodPut, path+"/owner/1", "", http.StatusNoContent)
	request(guest, http.MethodDelete, path, "", http.StatusNotFound)
	request(owner, http.MethodDelete, path, "", http.StatusNoContent)

	var references int
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_collection_references").
			Scan(&references),
	)
	require.Zero(t, references)
}
