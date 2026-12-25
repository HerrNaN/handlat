package recipe

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/recipe/db"
	"github.com/herrnan/handlat/internal/util"
)

func recipeCollectionInvitationHash(token string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		return nil, sql.ErrNoRows
	}

	hash := sha256.Sum256(raw)

	return hash[:], nil
}

func (h *Handler) createRecipeCollectionInvitation(w http.ResponseWriter, r *http.Request) {
	id, err := recipeCollectionID(r.PathValue("id"))
	if err != nil {
		h.fail(w, err)
		return
	}

	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		h.fail(w, err)
		return
	}

	hash := sha256.Sum256(raw[:])
	now := time.Now()
	expiresAt := now.Add(24 * time.Hour)

	ctx := r.Context()

	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	if err := q.PurgeRecipeCollectionInvitations(ctx, now.Unix()); err != nil {
		h.fail(w, err)
		return
	}

	rows, err := q.CreateRecipeCollectionInvitation(ctx, db.CreateRecipeCollectionInvitationParams{
		TokenHash:          hash[:],
		RecipeCollectionID: id,
		UserID:             auth.UserID(ctx),
		ExpiresAt:          expiresAt.Unix(),
	})
	if err != nil || rows == 0 {
		h.membershipResponse(w, rows, err)
		return
	}

	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	h.respond(w, http.StatusCreated, struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expiresAt"`
	}{base64.RawURLEncoding.EncodeToString(raw[:]), expiresAt})
}

func (h *Handler) invitationError(w http.ResponseWriter, err error) {
	w.Header().Set("Cache-Control", "no-store")

	if errors.Is(err, sql.ErrNoRows) {
		util.WriteAPIError(w, http.StatusNotFound, "invitation_unavailable", nil)
		return
	}

	h.fail(w, err)
}

func (h *Handler) getRecipeCollectionInvitation(w http.ResponseWriter, r *http.Request) {
	hash, err := recipeCollectionInvitationHash(r.PathValue("token"))
	if err != nil {
		h.invitationError(w, err)
		return
	}

	invitation, err := h.queries.GetRecipeCollectionInvitation(
		r.Context(),
		db.GetRecipeCollectionInvitationParams{
			TokenHash: hash, Now: time.Now().Unix(),
		},
	)
	if err != nil {
		h.invitationError(w, err)
		return
	}

	h.respond(w, http.StatusOK, struct {
		Name      *string `json:"name"`
		Household bool    `json:"household"`
	}{invitation.Name, invitation.Household != 0})
}

func (h *Handler) acceptRecipeCollectionInvitation(w http.ResponseWriter, r *http.Request) {
	id, err := h.joinRecipeCollection(r)
	if err != nil {
		h.invitationError(w, err)
		return
	}

	h.respond(w, http.StatusOK, struct {
		ID string `json:"id"`
	}{strconv.FormatInt(id, 10)})
}

func (h *Handler) joinRecipeCollection(r *http.Request) (int64, error) {
	hash, err := recipeCollectionInvitationHash(r.PathValue("token"))
	if err != nil {
		return 0, err
	}

	ctx := r.Context()
	user := auth.UserID(ctx)

	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	id, err := q.ConsumeRecipeCollectionInvitation(ctx, db.ConsumeRecipeCollectionInvitationParams{
		TokenHash: hash, Now: time.Now().Unix(),
	})
	if err != nil {
		return 0, err
	}

	if err := q.AddRecipeCollectionMember(
		ctx,
		db.AddRecipeCollectionMemberParams{RecipeCollectionID: id, UserID: user},
	); err != nil {
		return 0, err
	}

	if _, err := q.EnableRecipes(ctx, user); err != nil {
		return 0, err
	}

	return id, tx.Commit()
}
