package recipe

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/recipe/db"
)

// Copy the stored values directly so scaling or formatting in the reader cannot change them.
func insertRecipe(ctx context.Context, q *db.Queries, value recipe, ownerID int64) (int64, error) {
	if value.CopyFrom == "" {
		return q.CreateRecipe(ctx, db.CreateRecipeParams{
			ID:       value.ID,
			OwnerID:  ownerID,
			Name:     value.Name,
			Portions: value.Portions,
			Source:   value.Source,
		})
	}

	rows, err := q.CopyRecipe(
		ctx,
		db.CopyRecipeParams{NewID: value.ID, OriginalID: value.CopyFrom, OwnerID: ownerID},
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

	owner, err := q.RecipeOwner(ctx, id)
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
		owner,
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

	owner, err := recipeCollectionID(r.PathValue("owner"))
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
		db.TransferRecipeParams{OwnerID: owner, RecipeID: id, UserID: auth.UserID(ctx)},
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
	if err := q.RemoveReference(
		ctx,
		db.RemoveReferenceParams{RecipeCollectionID: owner, RecipeID: id},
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
	ownerID int64,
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

	if collectionID == ownerID {
		return nil
	}

	return q.AddReference(
		ctx,
		db.AddReferenceParams{RecipeCollectionID: collectionID, RecipeID: id},
	)
}
