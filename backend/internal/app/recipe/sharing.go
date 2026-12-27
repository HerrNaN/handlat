package recipe

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/recipe/db"
)

// Copy the stored values directly so scaling or formatting in the reader cannot change them.
func insertRecipe(ctx context.Context, q *db.Queries, value recipe, householdID int64) (int64, error) {
	if value.CopyFrom == "" {
		return q.CreateRecipe(ctx, db.CreateRecipeParams{
			ID:          value.ID,
			HouseholdID: householdID,
			Name:        value.Name,
			Portions:    value.Portions,
			Source:      value.Source,
		})
	}

	rows, err := q.CopyRecipe(
		ctx,
		db.CopyRecipeParams{NewID: value.ID, OriginalID: value.CopyFrom, HouseholdID: householdID},
	)
	if err != nil || rows == 0 {
		return rows, err
	}

	return rows, q.CopyIngredients(
		ctx,
		db.CopyIngredientsParams{NewID: value.ID, OriginalID: value.CopyFrom},
	)
}

func (h *Handler) reference(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	user := auth.UserID(ctx)
	id := r.PathValue("recipe")
	destination := r.PathValue("id")

	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	household, err := q.RecipeHousehold(ctx, id)
	if err != nil {
		h.fail(w, err)
		return
	}

	if err := changeReference(
		ctx,
		q,
		user,
		destination,
		id,
		household,
		r.Method == http.MethodDelete,
	); err != nil {
		h.fail(w, err)
		return
	}

	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) transfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	household, err := recipeCollectionID(r.PathValue("owner"))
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
	id := r.PathValue("id")

	rows, err := q.TransferRecipe(
		ctx,
		db.TransferRecipeParams{HouseholdID: household, RecipeID: id, UserID: auth.UserID(ctx)},
	)
	if err != nil {
		h.fail(w, err)
		return
	}

	if rows == 0 {
		h.fail(w, sql.ErrNoRows)
		return
	}
	// The new household now includes the recipe implicitly.
	collectionID, err := q.InternalCollectionForHousehold(ctx, household)
	if err != nil {
		h.fail(w, err)
		return
	}

	if err := q.RemoveReference(
		ctx,
		db.RemoveReferenceParams{RecipeCollectionID: collectionID, RecipeID: id},
	); err != nil {
		h.fail(w, err)
		return
	}

	h.membershipResponse(w, rows, tx.Commit())
}

func changeReference(
	ctx context.Context,
	q *db.Queries,
	user []byte,
	destination, id string,
	householdID int64,
	remove bool,
) error {
	collectionID, err := recipeCollectionID(destination)
	if err != nil {
		return err
	}

	if _, err := q.GetRecipeCollection(
		ctx,
		db.GetRecipeCollectionParams{ID: collectionID, UserID: user},
	); err != nil {
		return err
	}

	if remove {
		return q.RemoveReference(
			ctx,
			db.RemoveReferenceParams{RecipeCollectionID: collectionID, RecipeID: id},
		)
	}

	destinationHouseholdID, err := q.HouseholdForCollection(ctx, collectionID)
	if err == nil && destinationHouseholdID == householdID {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	return q.AddReference(
		ctx,
		db.AddReferenceParams{RecipeCollectionID: collectionID, RecipeID: id},
	)
}
