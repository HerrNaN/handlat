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
	ID     string  `json:"id"`
	Name   *string `json:"name"`
	Shared bool    `json:"shared"`
}

func (h *Handler) registerCookbooks(
	mux *http.ServeMux,
	requireSession func(http.Handler) http.Handler,
) {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /cookbooks", h.cookbooks)
	routes.HandleFunc("POST /cookbooks", h.createCookbook)
	routes.HandleFunc("GET /cookbooks/{id}", h.getCookbook)
	routes.HandleFunc("DELETE /cookbooks/{id}", h.leaveCookbook)
	routes.HandleFunc("POST /cookbooks/{id}/invitations", h.createCookbookInvitation)
	protected := requireSession(routes)
	mux.Handle("/cookbooks", protected)
	mux.Handle("/cookbooks/", protected)

	acceptInvitation := requireSession(http.HandlerFunc(h.acceptCookbookInvitation))
	mux.HandleFunc("GET /invitations/cookbooks/{token}", h.getCookbookInvitation)
	mux.Handle("POST /invitations/cookbooks/{token}/accept", acceptInvitation)
	// Preserve the original endpoints for clients still using them.
	mux.HandleFunc("GET /cookbook-invitations/{token}", h.getCookbookInvitation)
	mux.Handle("POST /cookbook-invitations/{token}", acceptInvitation)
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
	if privateOnly == 0 {
		if requested == "" {
			return 0, errCookbookRequired
		}

		return cookbookID(requested)
	}

	ids, err := q.PrivateCookbooksForCreation(ctx, user)
	if err != nil {
		return 0, err
	}

	switch len(ids) {
	case 0:
		return insertCookbook(ctx, q, nil, user)
	case 1:
		return ids[0], nil
	default:
		return 0, errMultiplePrivateCookbooks
	}
}

func insertCookbook(ctx context.Context, q *db.Queries, name *string, user []byte) (int64, error) {
	id, err := q.InsertCookbook(ctx, name)
	if err != nil {
		return 0, err
	}

	return id, q.AddCookbookMember(ctx, db.AddCookbookMemberParams{CookbookID: id, UserID: user})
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
			ID: strconv.FormatInt(row.ID, 10), Name: row.Name, Shared: row.Shared != 0,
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

	h.membershipResponse(w, rows, tx.Commit())
}

func (h *Handler) rollback(tx *sql.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		h.log.Error("Roll back cookbook or recipe transaction", "error", err)
	}
}
