package recipe

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/list"
	"github.com/herrnan/handlat/internal/app/recipe/db"
	"github.com/herrnan/handlat/internal/util"
)

const (
	maxNameLength  = 200
	maxIngredients = 100
	maxPortions    = 1<<53 - 1
)

var (
	errDisabled       = errors.New("recipes experiment is disabled")
	errOwnerRequired  = errors.New("choose a household")
	errHouseholdGrant = errors.New("household recipe creation requires approval")
)

type ingredient struct {
	Name   string     `json:"name"`
	Amount *string    `json:"amount,omitempty"`
	Unit   *list.Unit `json:"unit,omitempty"`
}

type recipe struct {
	ID                 string       `json:"id,omitempty"`
	OwnerID            string       `json:"ownerId,omitempty"`
	RecipeCollectionID string       `json:"recipeCollectionId,omitempty"`
	Name               string       `json:"name"`
	Source             *string      `json:"source,omitempty"`
	Portions           int64        `json:"portions"`
	Ingredients        []ingredient `json:"ingredients"`
}

type summary struct {
	OwnerID    string `json:"ownerId,omitempty"`
	Referenced bool   `json:"referenced,omitempty"`
	Editable   bool   `json:"editable,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
}

type Handler struct {
	conn    *sql.DB
	queries *db.Queries
	log     *slog.Logger
}

func New(conn *sql.DB, log *slog.Logger) *Handler {
	return &Handler{conn: conn, queries: db.New(conn), log: log}
}

func (h *Handler) Register(mux *http.ServeMux, requireSession func(http.Handler) http.Handler) {
	h.registerRecipes(mux, requireSession, 0)
	h.registerRecipeCollections(mux, requireSession)
}

// RegisterPrivate preserves the scope of existing MCP grants.
func (h *Handler) RegisterPrivate(
	mux *http.ServeMux,
	requireSession func(http.Handler) http.Handler,
) {
	h.registerRecipes(mux, requireSession, 1)
}

func (h *Handler) registerRecipes(
	mux *http.ServeMux,
	requireSession func(http.Handler) http.Handler,
	privateOnly int64,
) {
	routes := http.NewServeMux()
	routes.HandleFunc(
		"GET /recipes",
		func(w http.ResponseWriter, r *http.Request) { h.index(w, r, privateOnly) },
	)
	routes.HandleFunc("POST /recipes/enable", h.enable)
	routes.HandleFunc(
		"POST /recipes",
		func(w http.ResponseWriter, r *http.Request) { h.save(w, r, privateOnly) },
	)
	routes.HandleFunc(
		"GET /recipes/{id}",
		func(w http.ResponseWriter, r *http.Request) { h.get(w, r, privateOnly) },
	)
	routes.HandleFunc(
		"PUT /recipes/{id}",
		func(w http.ResponseWriter, r *http.Request) { h.save(w, r, privateOnly) },
	)
	routes.HandleFunc(
		"DELETE /recipes/{id}",
		func(w http.ResponseWriter, r *http.Request) { h.delete(w, r, privateOnly) },
	)
	protected := requireSession(routes)
	mux.Handle("/recipes", protected)
	mux.Handle("/recipes/", protected)
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request, privateOnly int64) {
	ctx := r.Context()
	user := auth.UserID(ctx)

	enabled, err := h.queries.RecipesEnabled(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}

	result := struct {
		Enabled bool      `json:"enabled"`
		Recipes []summary `json:"recipes"`
	}{Enabled: enabled == 1, Recipes: []summary{}}

	if result.Enabled {
		rows, err := h.queries.ListAccessibleRecipes(ctx, db.ListAccessibleRecipesParams{
			UserID: user, PrivateOnly: privateOnly,
		})
		if err != nil {
			h.fail(w, err)
			return
		}

		for _, row := range rows {
			result.Recipes = append(result.Recipes, summary{ID: row.ID, Name: row.Name})
		}
	}

	h.respond(w, http.StatusOK, result)
}

func (h *Handler) enable(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if _, err := h.queries.EnableRecipes(ctx, auth.UserID(ctx)); err != nil {
		h.fail(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func load(
	ctx context.Context,
	q *db.Queries,
	id string,
	user []byte,
	privateOnly int64,
) (recipe, error) {
	rows, err := q.GetRecipe(
		ctx,
		db.GetRecipeParams{ID: id, UserID: user, PrivateOnly: privateOnly},
	)
	if err != nil {
		return recipe{}, err
	}

	if len(rows) == 0 {
		return recipe{}, sql.ErrNoRows
	}

	first := rows[0]

	result := recipe{
		ID: first.ID, Name: first.Name, Portions: first.Portions,
		Source:      first.Source,
		Ingredients: make([]ingredient, 0, len(rows)),
	}
	if privateOnly == 0 && first.Editable != 0 {
		result.OwnerID = strconv.FormatInt(first.OwnerID, 10)
	}

	for _, row := range rows {
		if row.IngredientName != nil {
			result.Ingredients = append(result.Ingredients, ingredient{
				Name: *row.IngredientName, Amount: row.Amount, Unit: (*list.Unit)(row.Unit),
			})
		}
	}

	return result, nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, privateOnly int64) {
	result, err := load(
		r.Context(),
		h.queries,
		r.PathValue("id"),
		auth.UserID(r.Context()),
		privateOnly,
	)
	if err != nil {
		h.fail(w, err)
		return
	}

	h.respond(w, http.StatusOK, result)
}

func validName(value *string) bool {
	*value = strings.TrimSpace(*value)
	return *value != "" && utf8.RuneCountInString(*value) <= maxNameLength
}

func readRecipe(w http.ResponseWriter, r *http.Request) (recipe, bool) {
	var value recipe

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	decoder.DisallowUnknownFields()

	if decoder.Decode(&value) != nil || decoder.Decode(new(any)) != io.EOF {
		return value, false
	}

	if r.Method == http.MethodPut {
		value.ID = r.PathValue("id")
	}

	id, err := uuid.Parse(value.ID)
	if err != nil || id == uuid.Nil || !validName(&value.Name) ||
		value.Portions < 1 || value.Portions > maxPortions ||
		len(value.Ingredients) == 0 || len(value.Ingredients) > maxIngredients {
		return value, false
	}

	// An omitted source preserves the current value. An empty string clears it.
	if value.Source != nil {
		*value.Source = strings.TrimSpace(*value.Source)
		if *value.Source == "" && r.Method == http.MethodPost {
			value.Source = nil
		}
	}

	value.ID = id.String()
	for i := range value.Ingredients {
		item := &value.Ingredients[i]
		if !validName(&item.Name) || !list.NormalizeAmount(item.Amount) ||
			(item.Unit != nil && !item.Unit.Valid()) {
			return value, false
		}
	}

	return value, true
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request, privateOnly int64) {
	value, ok := readRecipe(w, r)
	if !ok || value.OwnerID != "" && r.Method != http.MethodPost ||
		value.RecipeCollectionID != "" && (r.Method != http.MethodPost || privateOnly != 0) {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_recipe", nil)
		return
	}

	created := r.Method == http.MethodPost

	result, err := h.store(r.Context(), value, created, privateOnly)
	if err != nil {
		h.fail(w, err)
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}

	if privateOnly != 0 && created && result.Ingredients == nil {
		h.respond(w, status, map[string]string{"id": result.ID})
		return
	}

	h.respond(w, status, result)
}

type householdCreationKey struct{}

// WithHouseholdCreation permits MCP creation only. All other MCP operations require a sole member.
func WithHouseholdCreation(ctx context.Context) context.Context {
	return context.WithValue(ctx, householdCreationKey{}, true)
}

func saveReference(
	ctx context.Context,
	q *db.Queries,
	user []byte,
	destination, id string,
	ownerID int64,
) error {
	collectionID, err := recipeCollectionID(destination)
	if err != nil || collectionID == ownerID {
		return err
	}

	if _, err := q.GetRecipeCollection(
		ctx,
		db.GetRecipeCollectionParams{ID: collectionID, UserID: user},
	); err != nil {
		return err
	}

	return q.AddReference(
		ctx,
		db.AddReferenceParams{RecipeCollectionID: collectionID, RecipeID: id},
	)
}

func (h *Handler) store(
	ctx context.Context,
	value recipe,
	create bool,
	privateOnly int64,
) (recipe, error) {
	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		return recipe{}, err
	}

	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	user := auth.UserID(ctx)
	writeIngredients := true

	var (
		ownerID int64
		shared  bool
	)

	if create {
		enabled, err := q.RecipesEnabled(ctx, user)
		if err != nil {
			return recipe{}, err
		}

		if enabled != 1 {
			return recipe{}, errDisabled
		}

		owner, err := resolveOwner(ctx, q, value.OwnerID, user)
		if errors.Is(err, sql.ErrNoRows) && value.OwnerID == "" {
			return recipe{}, errOwnerRequired
		}

		if err != nil {
			return recipe{}, err
		}

		if privateOnly != 0 && owner.Shared != 0 && ctx.Value(householdCreationKey{}) != true {
			return recipe{}, errHouseholdGrant
		}

		ownerID = owner.OwnerID
		shared = owner.Shared != 0

		rows, err := q.CreateRecipe(ctx, db.CreateRecipeParams{
			ID:       value.ID,
			OwnerID:  ownerID,
			Name:     value.Name,
			Portions: value.Portions,
			Source:   value.Source,
		})
		if err != nil {
			return recipe{}, err
		}

		writeIngredients = rows != 0
		if writeIngredients && value.RecipeCollectionID != "" {
			if err := saveReference(
				ctx,
				q,
				user,
				value.RecipeCollectionID,
				value.ID,
				ownerID,
			); err != nil {
				return recipe{}, err
			}
		}
	} else {
		rows, err := q.UpdateRecipe(ctx, db.UpdateRecipeParams{
			ID:          value.ID,
			UserID:      user,
			Name:        value.Name,
			Portions:    value.Portions,
			Source:      value.Source,
			PrivateOnly: privateOnly,
		})
		if err != nil {
			return recipe{}, err
		}

		if rows == 0 {
			return recipe{}, sql.ErrNoRows
		}

		if err := q.ClearRecipeIngredients(ctx, value.ID); err != nil {
			return recipe{}, err
		}
	}

	if writeIngredients {
		for position, item := range value.Ingredients {
			if err := q.AddRecipeIngredient(ctx, db.AddRecipeIngredientParams{
				RecipeID: value.ID, Position: int64(position), Name: item.Name,
				Amount: item.Amount, Unit: (*string)(item.Unit),
			}); err != nil {
				return recipe{}, err
			}
		}
	}

	// A create-only grant must never read household content through an ID collision.
	if create && privateOnly != 0 && shared {
		owner, err := q.RecipeOwner(ctx, value.ID)
		if err != nil {
			return recipe{}, err
		}

		if owner != ownerID {
			return recipe{}, sql.ErrNoRows
		}

		return recipe{ID: value.ID}, tx.Commit()
	}

	result, err := load(ctx, q, value.ID, user, privateOnly)
	if err != nil {
		return recipe{}, err
	}

	if create && privateOnly == 0 && result.OwnerID != strconv.FormatInt(ownerID, 10) {
		return recipe{}, sql.ErrNoRows
	}

	return result, tx.Commit()
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request, privateOnly int64) {
	rows, err := h.queries.DeleteRecipe(r.Context(), db.DeleteRecipeParams{
		ID: r.PathValue("id"), UserID: auth.UserID(r.Context()), PrivateOnly: privateOnly,
	})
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

func (h *Handler) respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(value); err != nil {
		h.log.Error("Write recipe response", "error", err)
	}
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		util.WriteAPIError(w, http.StatusNotFound, "recipe_unavailable", nil)
	case errors.Is(err, errOwnerRequired):
		util.WriteAPIError(w, http.StatusConflict, "household_required", nil)
	case errors.Is(err, errHouseholdGrant):
		util.WriteAPIError(w, http.StatusForbidden, "household_creation_denied", nil)
	case errors.Is(err, errDisabled):
		util.WriteAPIError(w, http.StatusForbidden, "recipes_disabled", nil)
	default:
		h.log.Error("Recipe operation failed", "error", err)
		util.WriteAPIError(w, http.StatusInternalServerError, "server_error", nil)
	}
}
