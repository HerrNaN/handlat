package recipe_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/herrnan/handlat/internal/app/recipe"
)

func TestRecipeSteps(t *testing.T) {
	ctx := t.Context()
	conn, err := database.Open(ctx, filepath.Join(t.TempDir(), "recipe-steps.sqlite"))
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, conn.Close()) })
	requireOK(t, migrations.Up(conn))

	owner := createSession(t, conn, "owner")
	guest := createSession(t, conn, "guest")
	authentication, err := auth.New(conn, "localhost", "http://localhost", slog.Default())
	requireOK(t, err)

	mux := http.NewServeMux()
	recipe.New(conn, slog.Default()).Register(mux, authentication.RequireSession)
	request := requests(t, mux)

	const (
		root = "/recipes"
		id   = "68a96b78-b9c6-4fee-a942-8f5184d78b50"
		path = root + "/" + id
	)

	type step struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}

	type draft struct {
		Name        string           `json:"name"`
		Portions    int              `json:"portions"`
		Ingredients []map[string]any `json:"ingredients"`
		Steps       *[]step          `json:"steps,omitempty"`
	}

	steps := []step{
		{"372b997a-a80e-4235-aedf-fd6b15f0fb99", "  Heat the oil.\r\nStir.\r\n\r\n  "},
		{"5ab2ddbc-53e4-40e6-9f6c-15da6155263d", "Add the tomatoes."},
	}
	value := draft{
		Name: "Tomato soup", Portions: 2, Ingredients: []map[string]any{{"name": "Tomatoes"}},
		Steps: &steps,
	}
	encode := func(value any) string {
		t.Helper()

		body, err := json.Marshal(value)
		requireOK(t, err)

		return string(body)
	}
	check := func(body string, want []step) {
		t.Helper()

		var got draft

		requireOK(t, json.Unmarshal([]byte(body), &got))

		if got.Steps == nil && len(want) == 0 {
			return
		}

		if got.Steps == nil || !slices.Equal(*got.Steps, want) {
			t.Fatalf("stored recipe = %s, want steps %+v", body, want)
		}
	}

	request(owner, http.MethodPost, root+"/enable", "", http.StatusNoContent)

	create := func() string {
		return `{"id":"` + id + `","cookbookId":"1",` + encode(value)[1:]
	}

	check(request(owner, http.MethodPost, root, create(), http.StatusCreated), steps)
	check(request(owner, http.MethodGet, path, "", http.StatusOK), steps)
	request(guest, http.MethodGet, path, "", http.StatusNotFound)
	request(guest, http.MethodPut, path, encode(value), http.StatusNotFound)

	changed := []step{steps[1], {steps[0].ID, "Heat the oil on low."}}
	value.Steps = &changed

	check(request(owner, http.MethodPost, root, create(), http.StatusCreated), steps)
	check(request(owner, http.MethodPut, path, encode(value), http.StatusOK), changed)

	for _, invalid := range [][]step{
		{steps[0], {strings.ToUpper(steps[0].ID), "Duplicate"}},
		{{"bad-id", "Invalid ID"}},
		{{steps[0].ID, " \r\n\t "}},
		{{steps[0].ID, strings.Repeat("😀", 20_001)}},
	} {
		value.Steps = &invalid
		request(owner, http.MethodPut, path, encode(value), http.StatusBadRequest)
	}

	// An older web client can update the recipe without knowing about steps.
	value.Steps = nil
	value.Name = "Weeknight tomato soup"
	check(request(owner, http.MethodPut, path, encode(value), http.StatusOK), changed)
	check(request(owner, http.MethodGet, path, "", http.StatusOK), changed)

	value.Steps = &[]step{}
	check(request(owner, http.MethodPut, path, encode(value), http.StatusOK), nil)
	check(request(owner, http.MethodGet, path, "", http.StatusOK), nil)

	value.Steps = &steps
	request(owner, http.MethodPut, path, encode(value), http.StatusOK)
	request(owner, http.MethodDelete, path, "", http.StatusNoContent)

	var remaining int

	requireOK(t, conn.QueryRowContext(ctx, "SELECT count(*) FROM recipe_steps").Scan(&remaining))

	if remaining != 0 {
		t.Fatalf("%d steps remained after deleting the recipe", remaining)
	}
}
