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

func TestSharedCookbooks(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "cookbooks.sqlite"))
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
	privateMux := http.NewServeMux()
	handler.RegisterPrivate(privateMux, authentication.RequireSession)
	privateRequest := requests(t, privateMux)

	const (
		books   = "/cookbooks"
		recipes = "/recipes"
	)

	createBook := func(account, name string) string {
		t.Helper()

		var book struct{ ID string }

		body := request(account, http.MethodPost, books, `{"name":"`+name+`"}`, http.StatusCreated)
		require.NoError(t, json.Unmarshal([]byte(body), &book))
		require.NotEmpty(t, book.ID)

		return books + "/" + book.ID
	}
	expectDefault := func(account, path string) {
		t.Helper()

		var overview []struct {
			ID        string
			IsDefault bool
		}

		body := request(account, http.MethodGet, books, "", http.StatusOK)
		require.NoError(t, json.Unmarshal([]byte(body), &overview))

		var defaults []string

		for _, item := range overview {
			if item.IsDefault {
				defaults = append(defaults, books+"/"+item.ID)
			}
		}

		require.Equal(t, []string{path}, defaults)
	}
	invite := func(book string) string {
		t.Helper()

		var invitation struct{ Token string }

		body := request(owner, http.MethodPost, book+"/invitations", "", http.StatusCreated)
		require.NoError(t, json.Unmarshal([]byte(body), &invitation))
		require.NotEmpty(t, invitation.Token)

		return "/cookbook-invitations/" + invitation.Token
	}

	request(owner, http.MethodPost, recipes+"/enable", "", http.StatusNoContent)
	first := createBook(owner, "Home")
	second := createBook(owner, "Family")
	third := createBook(owner, "Baking")
	expectDefault(owner, first)
	request(owner, http.MethodPut, second+"/default", "", http.StatusNoContent)
	expectDefault(owner, second)
	request(owner, http.MethodDelete, second+"/default", "", http.StatusMethodNotAllowed)
	expectDefault(owner, second)

	const (
		id    = "68a96b78-b9c6-4fee-a942-8f5184d78b50"
		draft = `{"name":"Salsa","portions":4,"ingredients":[{"name":"Tomatoes"}]}`
	)

	body := `{"id":"` + id + `",` + draft[1:]
	path := recipes + "/" + id
	request(owner, http.MethodPost, recipes, body, http.StatusCreated)
	require.Contains(t, request(owner, http.MethodGet, second, "", http.StatusOK), "Salsa")
	require.NotContains(t, request(owner, http.MethodGet, first, "", http.StatusOK), "Salsa")

	request(guest, http.MethodGet, second, "", http.StatusNotFound)
	request(guest, http.MethodPut, second+"/default", "", http.StatusNotFound)
	request(guest, http.MethodDelete, second, "", http.StatusNotFound)
	request(guest, http.MethodPost, second+"/invitations", "", http.StatusNotFound)

	expired := invite(second)
	_, err = conn.ExecContext(
		ctx,
		"UPDATE cookbook_invitations SET expires_at = ?",
		time.Now().Add(-time.Minute).Unix(),
	)
	require.NoError(t, err)
	request(guest, http.MethodPost, expired, "", http.StatusNotFound)

	invitation := invite(second)
	require.JSONEq(
		t,
		`{"name":"Family"}`,
		request("", http.MethodGet, invitation, "", http.StatusOK),
	)
	request("", http.MethodPost, invitation, "", http.StatusUnauthorized)
	request(guest, http.MethodPost, invitation, "", http.StatusOK)
	request(outsider, http.MethodPost, invitation, "", http.StatusNotFound)
	request("", http.MethodGet, invitation, "", http.StatusNotFound)
	expectDefault(guest, second)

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
	request(guest, http.MethodPut, path, updated, http.StatusOK)
	require.Contains(t, request(owner, http.MethodGet, path, "", http.StatusOK), "Tomato Salsa")
	privateRequest(owner, http.MethodGet, path, "", http.StatusNotFound)
	privateRequest(owner, http.MethodPut, path, updated, http.StatusNotFound)
	privateRequest(owner, http.MethodDelete, path, "", http.StatusNotFound)
	require.NotContains(
		t,
		privateRequest(owner, http.MethodGet, recipes, "", http.StatusOK),
		"Salsa",
	)

	const guestID = "53ee1a5f-2fe0-4640-b15e-cee8f340683c"

	guestBody := strings.Replace(body, id, guestID, 1)
	request(guest, http.MethodPost, recipes, guestBody, http.StatusCreated)
	request(owner, http.MethodGet, recipes+"/"+guestID, "", http.StatusOK)
	request(guest, http.MethodDelete, recipes+"/"+guestID, "", http.StatusNoContent)
	request(owner, http.MethodGet, recipes+"/"+guestID, "", http.StatusNotFound)

	request(outsider, http.MethodPost, recipes+"/enable", "", http.StatusNoContent)

	explicit := `{"cookbookId":"` + strings.TrimPrefix(second, books+"/") + `",` + guestBody[1:]
	request(outsider, http.MethodPost, recipes, explicit, http.StatusNotFound)
	request(outsider, http.MethodGet, path, "", http.StatusNotFound)
	request(outsider, http.MethodPut, path, updated, http.StatusNotFound)
	request(outsider, http.MethodDelete, path, "", http.StatusNotFound)

	request(owner, http.MethodDelete, second, "", http.StatusNoContent)
	expectDefault(owner, first)
	request(owner, http.MethodGet, third, "", http.StatusOK)
	request(owner, http.MethodGet, path, "", http.StatusNotFound)
	request(guest, http.MethodGet, path, "", http.StatusOK)
	expectDefault(guest, second)
}
