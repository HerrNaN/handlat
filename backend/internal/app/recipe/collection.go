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

type recipeCollection struct {
	ID          string  `json:"id"`
	HouseholdID string  `json:"householdId,omitempty"`
	Name        *string `json:"name"`
	Kind        string  `json:"kind"`
	IsDefault   bool    `json:"isDefault"`
	Shared      bool    `json:"shared"`
}

func (h *Handler) registerRecipeCollections(
	mux *http.ServeMux,
	requireSession func(http.Handler) http.Handler,
) {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /recipe-collections", h.recipeCollections)
	routes.HandleFunc("POST /recipe-collections", h.createRecipeCollection)
	routes.HandleFunc("GET /recipe-collections/{id}", h.getRecipeCollection)
	routes.HandleFunc("DELETE /recipe-collections/{id}", h.deleteRecipeCollection)
	routes.HandleFunc("DELETE /recipe-collections/{id}/membership", h.leaveRecipeCollection)
	routes.HandleFunc(
		"POST /recipe-collections/{id}/invitations",
		h.createRecipeCollectionInvitation,
	)
	routes.HandleFunc("PUT /recipe-collections/{id}/default", h.setDefaultHousehold)
	routes.HandleFunc("PUT /recipe-collections/{id}/references/{recipe}", h.reference)
	routes.HandleFunc("DELETE /recipe-collections/{id}/references/{recipe}", h.reference)
	routes.HandleFunc("PUT /recipe-collections/{id}/name", h.renameHousehold)
	protected := requireSession(routes)
	mux.Handle("/recipe-collections", protected)
	mux.Handle("/recipe-collections/", protected)

	acceptInvitation := requireSession(http.HandlerFunc(h.acceptRecipeCollectionInvitation))
	mux.HandleFunc("GET /invitations/recipe-collections/{token}", h.getRecipeCollectionInvitation)
	mux.Handle("POST /invitations/recipe-collections/{token}/accept", acceptInvitation)
}

func recipeCollectionID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, sql.ErrNoRows
	}

	return id, nil
}

func resolveHousehold(
	ctx context.Context,
	q *db.Queries,
	requested string,
	user []byte,
) (db.ResolveHouseholdRow, error) {
	var id int64

	if requested != "" {
		parsed, err := recipeCollectionID(requested)
		if err != nil {
			return db.ResolveHouseholdRow{}, err
		}

		id = parsed
	}

	return q.ResolveHousehold(ctx, db.ResolveHouseholdParams{Requested: id, UserID: user})
}

func (h *Handler) setDefaultHousehold(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := auth.UserID(ctx)

	collectionID, err := recipeCollectionID(r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}

	householdID, err := h.queries.HouseholdMemberByCollection(
		ctx,
		db.HouseholdMemberByCollectionParams{CollectionID: collectionID, UserID: user},
	)
	if err != nil {
		h.fail(w, err)
		return
	}

	if err = h.queries.SetDefaultHousehold(
		ctx,
		db.SetDefaultHouseholdParams{UserID: user, HouseholdID: householdID},
	); err != nil {
		h.fail(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func insertRecipeCollection(
	ctx context.Context,
	q *db.Queries,
	name *string,
	user []byte,
	household bool,
) (int64, error) {
	id, err := q.InsertRecipeCollection(ctx, name)
	if err != nil {
		return 0, err
	}

	if household {
		householdID, err := q.InsertHousehold(ctx, id)
		if err != nil {
			return 0, err
		}

		if err := q.AddHouseholdMember(
			ctx,
			db.AddHouseholdMemberParams{HouseholdID: householdID, UserID: user},
		); err != nil {
			return 0, err
		}

		return id, q.DefaultSoleHousehold(ctx, user)
	}

	return id, joinCollection(ctx, q, id, user)
}

func joinCollection(ctx context.Context, q *db.Queries, id int64, user []byte) error {
	householdID, err := q.HouseholdForCollection(ctx, id)
	switch {
	case err == nil:
		if err := q.AddHouseholdMember(
			ctx,
			db.AddHouseholdMemberParams{HouseholdID: householdID, UserID: user},
		); err != nil {
			return err
		}
	case errors.Is(err, sql.ErrNoRows):
		if err := q.AddRecipeCollectionMember(
			ctx,
			db.AddRecipeCollectionMemberParams{RecipeCollectionID: id, UserID: user},
		); err != nil {
			return err
		}
	default:
		return err
	}

	return q.DefaultSoleHousehold(ctx, user)
}

func recipeCollectionRecipes(
	ctx context.Context,
	q *db.Queries,
	id int64,
	user []byte,
) ([]summary, error) {
	rows, err := q.ListRecipes(ctx, db.ListRecipesParams{RecipeCollectionID: id, UserID: user})

	result := make([]summary, 0, len(rows))
	for _, row := range rows {
		item := summary{
			ID:         row.ID,
			Name:       row.Name,
			Editable:   row.Editable != 0,
			Referenced: row.Referenced != 0,
		}
		if item.Editable {
			item.HouseholdID = strconv.FormatInt(row.HouseholdID, 10)
		}

		result = append(result, item)
	}

	return result, err
}

func (h *Handler) recipeCollections(w http.ResponseWriter, r *http.Request) {
	rows, err := h.queries.RecipeCollections(r.Context(), auth.UserID(r.Context()))
	if err != nil {
		h.fail(w, err)
		return
	}

	result := make([]recipeCollection, 0, len(rows))
	for _, row := range rows {
		item := recipeCollection{
			ID:        strconv.FormatInt(row.ID, 10),
			Name:      row.Name,
			Shared:    row.Shared != 0,
			Kind:      row.Kind,
			IsDefault: row.IsDefault != 0,
		}
		if row.HouseholdID != nil {
			item.HouseholdID = strconv.FormatInt(*row.HouseholdID, 10)
		}

		result = append(result, item)
	}

	h.respond(w, http.StatusOK, result)
}

func (h *Handler) getRecipeCollection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := auth.UserID(ctx)

	id, err := recipeCollectionID(r.PathValue("id"))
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

	value, err := q.GetRecipeCollection(ctx, db.GetRecipeCollectionParams{ID: id, UserID: user})
	if err != nil {
		h.fail(w, err)
		return
	}

	recipes, err := recipeCollectionRecipes(ctx, q, id, user)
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

func (h *Handler) renameHousehold(w http.ResponseWriter, r *http.Request) {
	id, err := recipeCollectionID(r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}

	var input struct {
		Name string `json:"name"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()

	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF ||
		!validName(&input.Name) {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_recipe_collection", nil)
		return
	}

	rows, err := h.queries.RenameHousehold(
		r.Context(),
		db.RenameHouseholdParams{ID: id, Name: &input.Name, UserID: auth.UserID(r.Context())},
	)
	h.membershipResponse(w, rows, err)
}

func (h *Handler) createRecipeCollection(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name      string `json:"name"`
		Household bool   `json:"household"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()

	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF ||
		!validName(&input.Name) {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_recipe_collection", nil)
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

	id, err := insertRecipeCollection(ctx, q, &input.Name, user, input.Household)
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

func (h *Handler) leaveRecipeCollection(w http.ResponseWriter, r *http.Request) {
	h.removeMember(w, r, false)
}

func (h *Handler) deleteRecipeCollection(w http.ResponseWriter, r *http.Request) {
	h.removeMember(w, r, true)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request, deleteCollection bool) {
	id, err := recipeCollectionID(r.PathValue("id"))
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

	householdID, err := q.HouseholdForCollection(ctx, id)
	rows := int64(0)

	switch {
	case err == nil:
		rows, err = q.RemoveHouseholdMember(
			ctx,
			db.RemoveHouseholdMemberParams{HouseholdID: householdID, UserID: user},
		)
	case errors.Is(err, sql.ErrNoRows):
		rows, err = q.RemoveRecipeCollectionMember(
			ctx,
			db.RemoveRecipeCollectionMemberParams{RecipeCollectionID: id, UserID: user},
		)
	}

	if err != nil || rows == 0 {
		h.membershipResponse(w, rows, err)
		return
	}

	remaining, err := q.CollectionAfterDeparture(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}

	// Roll back the removal if the action confirmed by the user no longer applies.
	lastMember := remaining.HasMembers == 0
	if deleteCollection != lastMember {
		util.WriteAPIError(w, http.StatusConflict, "membership_changed", nil)
		return
	}

	if deleteCollection {
		if remaining.OwnsRecipes != 0 {
			util.WriteAPIError(w, http.StatusConflict, "household_owns_recipes", nil)
			return
		}

		if err := q.DeleteEmptyRecipeCollection(ctx, id); err != nil {
			h.fail(w, err)
			return
		}
	}

	if err := q.DefaultSoleHousehold(ctx, user); err != nil {
		h.fail(w, err)
		return
	}

	h.membershipResponse(w, rows, tx.Commit())
}

func (h *Handler) rollback(tx *sql.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		h.log.Error("Roll back collection or recipe transaction", "error", err)
	}
}
