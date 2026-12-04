package recipe

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/recipe/db"
	"github.com/herrnan/handlat/internal/util"
)

type cookbook struct {
	ID        string  `json:"id"`
	Name      *string `json:"name"`
	Shared    bool    `json:"shared"`
	IsDefault bool    `json:"isDefault"`
}

func (h *Handler) registerCookbooks(
	mux *http.ServeMux,
	requireSession func(http.Handler) http.Handler,
) {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /cookbooks", h.cookbooks)
	routes.HandleFunc("POST /cookbooks", h.createCookbook)
	routes.HandleFunc("GET /cookbooks/{id}", h.getCookbook)
	routes.HandleFunc("PUT /cookbooks/{id}/default", h.setDefault)
	routes.HandleFunc("DELETE /cookbooks/{id}", h.leaveCookbook)
	routes.HandleFunc("POST /cookbooks/{id}/invitations", h.createCookbookInvitation)
	protected := requireSession(routes)
	mux.Handle("/cookbooks", protected)
	mux.Handle("/cookbooks/", protected)
	mux.HandleFunc("GET /cookbook-invitations/{token}", h.getCookbookInvitation)
	mux.Handle(
		"POST /cookbook-invitations/{token}",
		requireSession(http.HandlerFunc(h.acceptCookbookInvitation)),
	)
}

func cookbookID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, sql.ErrNoRows
	}

	return id, nil
}

func resolveCookbook(
	ctx context.Context,
	q *db.Queries,
	requested string,
	user []byte,
	privateOnly int64,
) (int64, error) {
	if requested != "" {
		return cookbookID(requested)
	}

	var (
		id  int64
		err error
	)
	if privateOnly != 0 {
		id, err = q.PrivateCookbook(ctx, user)
	} else {
		id, err = q.DefaultCookbook(ctx, user)
	}

	if errors.Is(err, sql.ErrNoRows) {
		return insertCookbook(ctx, q, nil, user)
	}

	return id, err
}

func addCookbookMember(ctx context.Context, q *db.Queries, id int64, user []byte) error {
	if err := q.AddCookbookMember(
		ctx,
		db.AddCookbookMemberParams{CookbookID: id, UserID: user},
	); err != nil {
		return err
	}

	return q.EnsureDefaultCookbook(ctx, user)
}

func insertCookbook(ctx context.Context, q *db.Queries, name *string, user []byte) (int64, error) {
	id, err := q.InsertCookbook(ctx, name)
	if err != nil {
		return 0, err
	}

	return id, addCookbookMember(ctx, q, id, user)
}

func cookbookRecipes(ctx context.Context, q *db.Queries, id int64, user []byte) ([]summary, error) {
	rows, err := q.ListRecipes(ctx, db.ListRecipesParams{CookbookID: id, UserID: user})

	result := make([]summary, 0, len(rows))
	for _, row := range rows {
		result = append(result, summary{row.ID, row.Name})
	}

	return result, err
}

func (h *Handler) cookbooks(w http.ResponseWriter, r *http.Request) {
	rows, err := h.queries.Cookbooks(r.Context(), auth.UserID(r.Context()))
	if err != nil {
		h.fail(w, err)
		return
	}

	result := make([]cookbook, 0, len(rows))
	for _, row := range rows {
		result = append(result, cookbook{
			ID: strconv.FormatInt(
				row.ID,
				10,
			),
			Name:      row.Name,
			Shared:    row.Shared != 0,
			IsDefault: row.IsDefault != 0,
		})
	}

	h.respond(w, http.StatusOK, result)
}

func (h *Handler) getCookbook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := auth.UserID(ctx)

	id, err := cookbookID(r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}

	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	value, err := q.GetCookbook(ctx, db.GetCookbookParams{ID: id, UserID: user})
	if err != nil {
		h.fail(w, err)
		return
	}

	recipes, err := cookbookRecipes(ctx, q, id, user)
	if err != nil {
		h.fail(w, err)
		return
	}

	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	h.respond(w, http.StatusOK, struct {
		ID      string    `json:"id"`
		Name    *string   `json:"name"`
		Recipes []summary `json:"recipes"`
	}{strconv.FormatInt(value.ID, 10), value.Name, recipes})
}

func (h *Handler) createCookbook(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()

	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF ||
		!validName(&input.Name) {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_cookbook", nil)
		return
	}

	ctx := r.Context()
	user := auth.UserID(ctx)

	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	enabled, err := q.RecipesEnabled(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}

	if enabled != 1 {
		h.fail(w, errDisabled)
		return
	}

	id, err := insertCookbook(ctx, q, &input.Name, user)
	if err != nil {
		h.fail(w, err)
		return
	}

	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	h.respond(w, http.StatusCreated, struct {
		ID string `json:"id"`
	}{strconv.FormatInt(id, 10)})
}

func (h *Handler) setDefault(w http.ResponseWriter, r *http.Request) {
	id, err := cookbookID(r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}

	rows, err := h.queries.SetDefaultCookbook(r.Context(), db.SetDefaultCookbookParams{
		CookbookID: id, UserID: auth.UserID(r.Context()),
	})
	h.membershipResponse(w, rows, err)
}

func (h *Handler) membershipResponse(w http.ResponseWriter, rows int64, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}

	if rows == 0 {
		h.fail(w, sql.ErrNoRows)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) leaveCookbook(w http.ResponseWriter, r *http.Request) {
	id, err := cookbookID(r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}

	ctx := r.Context()
	user := auth.UserID(ctx)

	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	rows, err := q.RemoveCookbookMember(
		ctx,
		db.RemoveCookbookMemberParams{CookbookID: id, UserID: user},
	)
	if err != nil || rows == 0 {
		h.membershipResponse(w, rows, err)
		return
	}

	if err := q.DeleteEmptyCookbook(ctx, id); err != nil {
		h.fail(w, err)
		return
	}

	if err := q.EnsureDefaultCookbook(ctx, user); err != nil {
		h.fail(w, err)
		return
	}

	h.membershipResponse(w, rows, tx.Commit())
}

func (h *Handler) rollback(tx *sql.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		h.log.Error("Roll back cookbook or recipe transaction", "error", err)
	}
}
