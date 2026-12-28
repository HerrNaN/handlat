package recipe_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/list"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/herrnan/handlat/internal/app/recipe"
	"github.com/stretchr/testify/require"
)

func TestRecipeCollections(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "collections.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))

	owner := createSession(t, conn, "owner")
	guest := createSession(t, conn, "guest")
	outsider := createSession(t, conn, "outsider")
	authentication, err := auth.New(conn, "localhost", "http://localhost", slog.Default())
	require.NoError(t, err)

	mux := http.NewServeMux()
	handler := recipe.New(conn, slog.Default())
	handler.Register(mux, authentication.RequireSession)
	list.New(conn, slog.Default()).Register(mux, authentication.RequireSession)
	request := requests(t, mux)

	const (
		collections = "/recipe-collections"
		recipes     = "/recipes"
	)

	createCollection := func(account, name string) string {
		t.Helper()

		var collection struct{ ID string }

		body := request(
			account,
			http.MethodPost,
			collections,
			`{"name":"`+name+`"}`,
			http.StatusCreated,
		)
		require.NoError(t, json.Unmarshal([]byte(body), &collection))
		require.NotEmpty(t, collection.ID)

		return collections + "/" + collection.ID
	}
	invite := func(collection string) string {
		t.Helper()

		var invitation struct{ Token string }

		body := request(owner, http.MethodPost, collection+"/invitations", "", http.StatusCreated)
		require.NoError(t, json.Unmarshal([]byte(body), &invitation))
		require.NotEmpty(t, invitation.Token)

		return "/invitations/recipe-collections/" + invitation.Token
	}

	request(owner, http.MethodPost, recipes+"/enable", "", http.StatusNoContent)

	request(
		owner,
		http.MethodPost,
		collections,
		`{"name":"Solo","household":true}`,
		http.StatusCreated,
	)
	first := collections + "/1"
	second := createCollection(owner, "Family")

	var household struct{ ID string }
	require.NoError(
		t,
		json.Unmarshal(
			[]byte(
				request(
					owner,
					http.MethodPost,
					collections,
					`{"name":"Home","household":true}`,
					http.StatusCreated,
				),
			),
			&household,
		),
	)
	home := collections + "/" + household.ID
	request(owner, http.MethodPut, home+"/default", "", http.StatusNoContent)
	request(owner, http.MethodPut, second+"/default", "", http.StatusNotFound)
	request(
		owner,
		http.MethodPut,
		second+"/name",
		`{"name":"Not a household"}`,
		http.StatusNotFound,
	)
	request(guest, http.MethodPut, home+"/name", `{"name":"Other"}`, http.StatusNotFound)
	request(owner, http.MethodPut, home+"/name", `{"name":"Our home"}`, http.StatusNoContent)
	require.Contains(t, request(owner, http.MethodGet, home, "", http.StatusOK), "Our home")

	const (
		id    = "68a96b78-b9c6-4fee-a942-8f5184d78b50"
		draft = `{"name":"Salsa","portions":4,"ingredients":[{"name":"Tomatoes"}]}`
	)

	body := `{"id":"` + id + `","recipeCollectionId":"` + strings.TrimPrefix(
		second,
		collections+"/",
	) + `",` + draft[1:]
	path := recipes + "/" + id
	request(owner, http.MethodPost, recipes, body, http.StatusCreated)
	require.Contains(t, request(owner, http.MethodGet, second, "", http.StatusOK), "Salsa")
	require.NotContains(t, request(owner, http.MethodGet, first, "", http.StatusOK), "Salsa")

	request(guest, http.MethodGet, second, "", http.StatusNotFound)
	request(guest, http.MethodDelete, second, "", http.StatusNotFound)
	request(guest, http.MethodPost, second+"/invitations", "", http.StatusNotFound)

	expired := invite(second)
	_, err = conn.ExecContext(
		ctx,
		"UPDATE recipe_collection_invitations SET expires_at = ?",
		time.Now().Add(-time.Minute).Unix(),
	)
	require.NoError(t, err)
	request(guest, http.MethodPost, expired+"/accept", "", http.StatusNotFound)

	invitation := invite(second)
	listInvitation := strings.Replace(
		invitation,
		"/invitations/recipe-collections/",
		"/invitations/lists/",
		1,
	)
	request("", http.MethodGet, listInvitation, "", http.StatusNotFound)
	request(guest, http.MethodPost, listInvitation+"/accept", "", http.StatusNotFound)
	require.JSONEq(
		t,
		`{"name":"Family","household":false}`,
		request("", http.MethodGet, invitation, "", http.StatusOK),
	)
	request("", http.MethodPost, invitation+"/accept", "", http.StatusUnauthorized)
	request(guest, http.MethodPost, invitation+"/accept", "", http.StatusOK)
	request(outsider, http.MethodPost, invitation+"/accept", "", http.StatusNotFound)
	request("", http.MethodGet, invitation, "", http.StatusNotFound)

	listBody := `{"name":"Owner groceries"}`
	require.Contains(
		t,
		request(owner, http.MethodPost, "/lists", listBody, http.StatusCreated),
		"Owner groceries",
	)
	require.NotContains(
		t,
		request(guest, http.MethodGet, "/lists", "", http.StatusOK),
		"Owner groceries",
	)

	updated := strings.Replace(draft, "Salsa", "Tomato Salsa", 1)
	request(guest, http.MethodPut, path, updated, http.StatusNotFound)
	request(guest, http.MethodDelete, path, "", http.StatusNotFound)
	require.Contains(t, request(guest, http.MethodGet, second, "", http.StatusOK), "Salsa")
	require.Contains(t, request(owner, http.MethodGet, home, "", http.StatusOK), "Salsa")
	request(owner, http.MethodDelete, home, "", http.StatusConflict)
	request(guest, http.MethodPost, invite(home)+"/accept", "", http.StatusOK)
	request(guest, http.MethodPut, path, updated, http.StatusOK)
	require.Contains(t, request(owner, http.MethodGet, path, "", http.StatusOK), "Tomato Salsa")

	const guestID = "53ee1a5f-2fe0-4640-b15e-cee8f340683c"

	guestBody := strings.Replace(body, id, guestID, 1)
	request(guest, http.MethodPost, recipes, guestBody, http.StatusCreated)
	request(owner, http.MethodGet, recipes+"/"+guestID, "", http.StatusOK)
	request(guest, http.MethodDelete, recipes+"/"+guestID, "", http.StatusNoContent)
	request(owner, http.MethodGet, recipes+"/"+guestID, "", http.StatusNotFound)

	request(outsider, http.MethodPost, recipes+"/enable", "", http.StatusNoContent)

	request(outsider, http.MethodPost, recipes, guestBody, http.StatusConflict)
	request(
		outsider,
		http.MethodPost,
		collections,
		`{"name":"Solo","household":true}`,
		http.StatusCreated,
	)
	request(outsider, http.MethodPost, recipes, guestBody, http.StatusNotFound)
	request(outsider, http.MethodGet, path, "", http.StatusOK)
	request(outsider, http.MethodGet, recipes+"/"+guestID, "", http.StatusNotFound)
	request(outsider, http.MethodPut, path, updated, http.StatusNotFound)
	request(outsider, http.MethodDelete, path, "", http.StatusNotFound)

	const membership = "/membership"

	require.Contains(
		t,
		request(owner, http.MethodDelete, second, "", http.StatusConflict),
		"membership_changed",
	)
	request(owner, http.MethodDelete, second+membership, "", http.StatusNoContent)
	require.Contains(
		t,
		request(guest, http.MethodDelete, second+membership, "", http.StatusConflict),
		"membership_changed",
	)
	require.Contains(t, request(guest, http.MethodGet, second, "", http.StatusOK), "Tomato Salsa")
	request(owner, http.MethodGet, first, "", http.StatusOK)
	request(guest, http.MethodDelete, second, "", http.StatusNoContent)
	request(owner, http.MethodGet, path, "", http.StatusOK)
	retryTarget := createCollection(owner, "Extra")
	request(
		owner,
		http.MethodPost,
		recipes,
		strings.Replace(
			body,
			`"recipeCollectionId":"`+strings.TrimPrefix(second, collections+"/"),
			`"recipeCollectionId":"`+strings.TrimPrefix(retryTarget, collections+"/"),
			1,
		),
		http.StatusCreated,
	)
	require.NotContains(t, request(owner, http.MethodGet, retryTarget, "", http.StatusOK), "Salsa")
	request(owner, http.MethodDelete, home+membership, "", http.StatusNoContent)
	request(owner, http.MethodPut, path, draft, http.StatusNotFound)
	request(owner, http.MethodPost, recipes, `{"id":"`+guestID+`",`+draft[1:], http.StatusCreated)
	require.Contains(t, request(owner, http.MethodGet, first, "", http.StatusOK), "Salsa")
	request(guest, http.MethodGet, path, "", http.StatusOK)
}

func TestLeaveDefaultHousehold(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "defaults.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))
	user := createSession(t, conn, "user")
	authentication, err := auth.New(conn, "localhost", "http://localhost", slog.Default())
	require.NoError(t, err)

	mux := http.NewServeMux()
	recipe.New(conn, slog.Default()).Register(mux, authentication.RequireSession)
	request := requests(t, mux)
	request(user, http.MethodPost, "/recipes/enable", "", http.StatusNoContent)

	const collections = "/recipe-collections"
	for _, name := range []string{"First", "Second", "Third"} {
		request(
			user,
			http.MethodPost,
			collections,
			`{"household":true,"name":"`+name+`"}`,
			http.StatusCreated,
		)
	}

	request(user, http.MethodDelete, collections+"/1", "", http.StatusNoContent)

	const draft = `{"id":"68a96b78-b9c6-4fee-a942-8f5184d78b50","name":"Soup","portions":1,"ingredients":[{"name":"Stock"}]}`
	request(user, http.MethodPost, "/recipes", draft, http.StatusConflict)
	request(user, http.MethodDelete, collections+"/2", "", http.StatusNoContent)
	require.Contains(
		t,
		request(user, http.MethodPost, "/recipes", draft, http.StatusCreated),
		`"ownerId":"3"`,
	)
}

func TestRecipeOwnership(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "ownership.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))

	owner := createSession(t, conn, "owner")
	authentication, err := auth.New(conn, "localhost", "http://localhost", slog.Default())
	require.NoError(t, err)

	mux := http.NewServeMux()
	recipe.New(conn, slog.Default()).Register(mux, authentication.RequireSession)
	request := requests(t, mux)

	request(owner, http.MethodPost, "/recipes/enable", "", http.StatusNoContent)
	request(
		owner,
		http.MethodPost,
		"/recipe-collections",
		`{"name":"Home","household":true}`,
		http.StatusCreated,
	)

	const (
		id   = "68a96b78-b9c6-4fee-a942-8f5184d78b50"
		body = `{"id":"` + id + `","name":"Soup","portions":2,"ingredients":[{"name":"Onions"}]}`
	)

	_, err = conn.ExecContext(ctx, `
		CREATE TEMP TRIGGER fail_ownership BEFORE INSERT ON recipe_ownership
		BEGIN SELECT RAISE(ABORT, 'ownership failed'); END;
	`)
	require.NoError(t, err)
	request(owner, http.MethodPost, "/recipes", body, http.StatusInternalServerError)

	var count int
	require.NoError(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM recipes").Scan(&count))
	require.Zero(t, count)

	_, err = conn.ExecContext(ctx, "DROP TRIGGER fail_ownership")
	require.NoError(t, err)
	request(owner, http.MethodPost, "/recipes", body, http.StatusCreated)
	request(owner, http.MethodPost, "/recipes", body, http.StatusCreated)
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_ownership WHERE recipe_id = ?", id).
			Scan(&count),
	)
	require.Equal(t, 1, count)

	_, err = conn.ExecContext(ctx, "INSERT INTO recipe_ownership SELECT * FROM recipe_ownership")
	require.ErrorContains(t, err, "UNIQUE constraint failed")
	_, err = conn.ExecContext(ctx, "DELETE FROM households")
	require.ErrorContains(t, err, "FOREIGN KEY constraint failed")

	request(owner, http.MethodDelete, "/recipes/"+id, "", http.StatusNoContent)
	require.NoError(
		t,
		conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_ownership").Scan(&count),
	)
	require.Zero(t, count)
}
