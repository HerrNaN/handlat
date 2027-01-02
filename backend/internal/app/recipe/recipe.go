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
	maxSteps       = 100
	maxStepText    = 20_000
)

var (
	errDisabled                 = errors.New("recipes experiment is disabled")
	errCookbookRequired         = errors.New("recipe creation requires a cookbook")
	errMultiplePrivateCookbooks = errors.New("multiple private cookbooks are available")
)

type ingredient struct {
	Name   string     `json:"name"`
	Amount *string    `json:"amount,omitempty"`
	Unit   *list.Unit `json:"unit,omitempty"`
}

type step struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type recipe struct {
	ID          string       `json:"id,omitempty"`
	CookbookID  string       `json:"cookbookId,omitempty"`
	Name        string       `json:"name"`
	Source      *string      `json:"source,omitempty"`
	Portions    int64        `json:"portions"`
	Ingredients []ingredient `json:"ingredients"`
	Steps       []step       `json:"steps,omitempty"`
}

type summary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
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
	h.registerCookbooks(mux, requireSession)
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
			result.Recipes = append(result.Recipes, summary{row.ID, row.Name})
		}
	}

	h.respond(w, http.StatusOK, result)
}

func (h *Handler) enable(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	tx, err := h.conn.BeginTx(ctx, nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)
	user := auth.UserID(ctx)

	changed, err := q.EnableRecipes(ctx, user)
	if err != nil {
		h.fail(w, err)
		return
	}

	// Only the first opt-in creates a cookbook. Repeated requests must respect deletion.
	if changed != 0 {
		if _, err := insertCookbook(ctx, q, nil, user); err != nil {
			h.fail(w, err)
			return
		}
	}

	if err := tx.Commit(); err != nil {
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
	if privateOnly == 0 {
		result.CookbookID = strconv.FormatInt(first.CollectionID, 10)

		steps, err := q.GetRecipeSteps(ctx, id)
		if err != nil {
			return recipe{}, err
		}

		for _, row := range steps {
			result.Steps = append(result.Steps, step{ID: row.ID, Text: row.Text})
		}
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
	ctx := r.Context()

	tx, err := h.conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	result, err := load(
		ctx,
		h.queries.WithTx(tx),
		r.PathValue("id"),
		auth.UserID(ctx),
		privateOnly,
	)
	if err != nil {
		h.fail(w, err)
		return
	}

	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	h.respond(w, http.StatusOK, result)
}

func validName(value *string) bool {
	*value = strings.TrimSpace(*value)
	return *value != "" && utf8.RuneCountInString(*value) <= maxNameLength
}

func validSteps(steps []step) bool {
	if len(steps) > maxSteps {
		return false
	}

	ids := make(map[uuid.UUID]bool, len(steps))
	length := 0

	for i := range steps {
		step := &steps[i]
		id, err := uuid.Parse(step.ID)
		length += utf8.RuneCountInString(step.Text)

		if err != nil || id == uuid.Nil || ids[id] || length > maxStepText ||
			strings.TrimSpace(step.Text) == "" {
			return false
		}

		step.ID = id.String()
		ids[id] = true
	}

	return true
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

	return value, validSteps(value.Steps)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request, privateOnly int64) {
	value, ok := readRecipe(w, r)
	if !ok || value.CookbookID != "" && (r.Method != http.MethodPost || privateOnly != 0) {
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

	h.respond(w, status, result)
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
	writeContents := true

	var collectionID int64

	if create {
		enabled, err := q.RecipesEnabled(ctx, user)
		if err != nil {
			return recipe{}, err
		}

		if enabled != 1 {
			return recipe{}, errDisabled
		}

		// An MCP retry for an existing private recipe needs no destination.
		if privateOnly != 0 {
			existing, err := load(ctx, q, value.ID, user, privateOnly)
			if err == nil {
				return existing, tx.Commit()
			}

			if !errors.Is(err, sql.ErrNoRows) {
				return recipe{}, err
			}
		}

		collectionID, err = resolveCookbook(ctx, q, value.CookbookID, user, privateOnly)
		if err != nil {
			return recipe{}, err
		}

		rows, err := q.CreateRecipe(ctx, db.CreateRecipeParams{
			ID:         value.ID,
			UserID:     user,
			Name:       value.Name,
			Portions:   value.Portions,
			Source:     value.Source,
			CookbookID: collectionID,
		})
		if err != nil {
			return recipe{}, err
		}

		writeContents = rows != 0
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

	if writeContents {
		for position, item := range value.Ingredients {
			if err := q.AddRecipeIngredient(ctx, db.AddRecipeIngredientParams{
				RecipeID: value.ID, Position: int64(position), Name: item.Name,
				Amount: item.Amount, Unit: (*string)(item.Unit),
			}); err != nil {
				return recipe{}, err
			}
		}

		// Legacy web clients and MCP updates omit steps. An empty array clears them.
		if value.Steps != nil {
			if err := q.ClearRecipeSteps(ctx, value.ID); err != nil {
				return recipe{}, err
			}

			for position, item := range value.Steps {
				if err := q.AddRecipeStep(ctx, db.AddRecipeStepParams{
					RecipeID: value.ID, ID: item.ID, Position: int64(position), Text: item.Text,
				}); err != nil {
					return recipe{}, err
				}
			}
		}
	}

	result, err := load(ctx, q, value.ID, user, privateOnly)
	if err != nil {
		return recipe{}, err
	}

	if create && !writeContents && privateOnly == 0 &&
		result.CookbookID != strconv.FormatInt(collectionID, 10) {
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
	case errors.Is(err, errCookbookRequired):
		util.WriteAPIError(w, http.StatusBadRequest, "cookbook_required", nil)
	case errors.Is(err, errMultiplePrivateCookbooks):
		util.WriteAPIError(w, http.StatusConflict, "multiple_private_cookbooks", nil)
	case errors.Is(err, errDisabled):
		util.WriteAPIError(w, http.StatusForbidden, "recipes_disabled", nil)
	default:
		h.log.Error("Recipe operation failed", "error", err)
		util.WriteAPIError(w, http.StatusInternalServerError, "server_error", nil)
	}
}
