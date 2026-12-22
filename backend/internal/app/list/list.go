package list

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/herrnan/handlat/internal/app/auth"
	"github.com/herrnan/handlat/internal/app/list/db"
	"github.com/herrnan/handlat/internal/util"
)

const (
	maxListNameLength   = 200
	maxItemTextLength   = 2000
	maxDepartmentLength = 100
)

type Handler struct {
	conn    *sql.DB
	queries *db.Queries
	log     *slog.Logger
	// Serializes subscription snapshots and publication with committed writes.
	mu          sync.Mutex
	subscribers map[string]map[chan listEvent]string
}

type Item struct {
	Amount     *string    `json:"amount,omitempty"`
	Unit       *Unit      `json:"unit,omitempty"`
	ID         string     `json:"id"`
	Text       string     `json:"text"`
	Department string     `json:"department"`
	CreatedAt  time.Time  `json:"createdAt"`
	CheckedAt  *time.Time `json:"checkedAt,omitempty"`
}

type List struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Items       []Item `json:"items"`
	MemberCount int64  `json:"memberCount"`
}

type Summary struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	ItemCount          int64  `json:"itemCount"`
	UncheckedItemCount int64  `json:"uncheckedItemCount"`
	MemberCount        int64  `json:"memberCount"`
	IsDefault          bool   `json:"isDefault,omitempty"`
}

func New(conn *sql.DB, log *slog.Logger) *Handler {
	return &Handler{
		conn:        conn,
		queries:     db.New(conn),
		log:         log,
		subscribers: make(map[string]map[chan listEvent]string),
	}
}

func (h *Handler) Register(mux *http.ServeMux, requireSession func(http.Handler) http.Handler) {
	routes := http.NewServeMux()
	routes.HandleFunc("GET /lists", h.index)
	routes.HandleFunc("POST /lists", h.create)
	routes.HandleFunc("PUT /lists/default", h.setDefault)
	routes.HandleFunc("GET /lists/{id}", h.get)
	routes.HandleFunc("GET /lists/{id}/events", h.stream)
	routes.HandleFunc("PATCH /lists/{id}", h.rename)
	routes.HandleFunc("DELETE /lists/{id}", h.leaveList)
	routes.HandleFunc("POST /lists/{id}/invitations", h.createInvitation)
	routes.HandleFunc("POST /lists/{id}/items", h.addItem)
	routes.HandleFunc("POST /lists/{id}/items/batch", h.addItems)
	routes.HandleFunc("PATCH /lists/{id}/items/{itemID}", h.updateItem)
	routes.HandleFunc("DELETE /lists/{id}/items/{itemID}", h.deleteItem)
	routes.HandleFunc("DELETE /lists/{id}/checked-items", h.deleteChecked)
	protected := requireSession(routes)
	mux.Handle("/lists", protected)
	mux.Handle("/lists/", protected)

	acceptInvitation := requireSession(http.HandlerFunc(h.acceptInvitation))
	mux.HandleFunc("GET /invitations/lists/{token}", h.getInvitation)
	mux.Handle("POST /invitations/lists/{token}/accept", acceptInvitation)
	// Preserve the original list endpoints used by MCP.
	mux.HandleFunc("GET /invitations/{token}", h.getInvitation)
	mux.Handle("POST /invitations/{token}/accept", acceptInvitation)
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request) {
	rows, err := h.queries.ListLists(r.Context(), auth.UserID(r.Context()))
	if err != nil {
		h.fail(w, err)
		return
	}

	result := make([]Summary, 0, len(rows))
	for _, row := range rows {
		result = append(result, Summary{
			ID:                 row.ID,
			Name:               row.Name,
			ItemCount:          row.ItemCount,
			UncheckedItemCount: row.UncheckedItemCount,
			MemberCount:        row.MemberCount,
			IsDefault:          row.IsDefault,
		})
	}

	h.respond(w, http.StatusOK, result)
}

func (h *Handler) setDefault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ListID string `json:"listId"`
	}
	if !decode(w, r, &body) {
		return
	}

	_, err := h.queries.SetDefaultShoppingList(r.Context(), db.SetDefaultShoppingListParams{
		ListID: body.ListID,
		UserID: auth.UserID(r.Context()),
	})
	if err != nil {
		h.fail(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}

	body.Name = strings.TrimSpace(body.Name)
	if !validText(body.Name, maxListNameLength) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_list_name",
			map[string]int{"min": 1, "max": maxListNameLength},
		)

		return
	}

	id, err := uuid.NewRandom()
	if err != nil {
		h.fail(w, err)
		return
	}

	tx, err := h.conn.BeginTx(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)
	if err := q.CreateList(
		r.Context(),
		db.CreateListParams{ID: id.String(), Name: body.Name, Now: now()},
	); err != nil {
		h.fail(w, err)
		return
	}

	if err := addMember(r.Context(), q, id.String(), auth.UserID(r.Context())); err != nil {
		h.fail(w, err)
		return
	}

	if err := tx.Commit(); err != nil {
		h.fail(w, err)
		return
	}

	w.Header().Set("Location", "/api/lists/"+id.String())
	h.respond(
		w,
		http.StatusCreated,
		List{ID: id.String(), Name: body.Name, Items: []Item{}, MemberCount: 1},
	)
}

func snapshot(ctx context.Context, q *db.Queries, value db.List) (List, error) {
	rows, err := q.ListItems(ctx, value.ID)
	if err != nil {
		return List{}, err
	}

	members, err := q.CountMembers(ctx, value.ID)
	if err != nil {
		return List{}, err
	}

	result := List{
		ID:          value.ID,
		Name:        value.Name,
		Items:       make([]Item, 0, len(rows)),
		MemberCount: members,
	}
	for _, row := range rows {
		var checkedAt *time.Time

		if row.CheckedAt != nil {
			timestamp := time.Unix(*row.CheckedAt, 0).UTC()
			checkedAt = &timestamp
		}

		result.Items = append(
			result.Items,
			Item{
				ID:         row.ID,
				Text:       row.Text,
				Department: row.Department,
				CreatedAt:  time.Unix(row.CreatedAt, 0).UTC(),
				CheckedAt:  checkedAt,
				Amount:     row.Amount,
				Unit:       (*Unit)(row.Unit),
			},
		)
	}

	return result, nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	tx, err := h.conn.BeginTx(r.Context(), nil)
	if err != nil {
		h.fail(w, err)
		return
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	value, err := accessibleList(r.Context(), q, r.PathValue("id"), auth.UserID(r.Context()))
	if err != nil {
		h.fail(w, err)
		return
	}

	result, err := snapshot(r.Context(), q, value)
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

// Transactions serialize writes in backend order. Authorization, field changes,
// timestamps, and the returned snapshot are atomic; no client version is needed.
func (h *Handler) commitChange(r *http.Request, change func(*db.Queries) error) (List, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	tx, err := h.conn.BeginTx(r.Context(), nil)
	if err != nil {
		return List{}, err
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	value, err := accessibleList(r.Context(), q, r.PathValue("id"), auth.UserID(r.Context()))
	if err != nil {
		return List{}, err
	}

	if err := q.TouchList(r.Context(), db.TouchListParams{ID: value.ID, Now: now()}); err != nil {
		return List{}, err
	}

	if err := change(q); err != nil {
		return List{}, err
	}

	value, err = q.GetList(r.Context(), value.ID)
	if err != nil {
		return List{}, err
	}

	result, err := snapshot(r.Context(), q, value)
	if err != nil {
		return List{}, err
	}

	if err := tx.Commit(); err != nil {
		return List{}, err
	}

	h.publish(value.ID, listEvent{List: result})

	return result, nil
}

func (h *Handler) mutate(w http.ResponseWriter, r *http.Request, change func(*db.Queries) error) {
	result, err := h.commitChange(r, change)
	if err != nil {
		h.fail(w, err)
		return
	}

	h.respond(w, http.StatusOK, result)
}

func (h *Handler) commitLeave(r *http.Request) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	tx, err := h.conn.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer h.rollback(tx)

	q := h.queries.WithTx(tx)

	value, err := accessibleList(r.Context(), q, r.PathValue("id"), auth.UserID(r.Context()))
	if err != nil {
		return err
	}

	if err := q.RemoveMember(
		r.Context(),
		db.RemoveMemberParams{ListID: value.ID, UserID: auth.UserID(r.Context())},
	); err != nil {
		return err
	}

	if err := q.EnsureDefaultShoppingList(r.Context(), auth.UserID(r.Context())); err != nil {
		return err
	}

	if err := q.DeleteEmptyList(r.Context(), value.ID); err != nil {
		return err
	}

	members, err := q.CountMembers(r.Context(), value.ID)
	if err != nil {
		return err
	}

	var remaining List
	if members > 0 {
		remaining, err = snapshot(r.Context(), q, value)
		if err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	h.revoke(value.ID, auth.UserID(r.Context()))

	if members > 0 {
		h.publish(value.ID, listEvent{List: remaining})
	}

	return nil
}

func (h *Handler) leaveList(w http.ResponseWriter, r *http.Request) {
	if err := h.commitLeave(r); err != nil {
		h.fail(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) rename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &body) {
		return
	}

	body.Name = strings.TrimSpace(body.Name)
	if !validText(body.Name, maxListNameLength) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_list_name",
			map[string]int{"min": 1, "max": maxListNameLength},
		)

		return
	}

	ctx := r.Context()

	h.mutate(w, r, func(q *db.Queries) error {
		return q.RenameList(
			ctx,
			db.RenameListParams{ID: r.PathValue("id"), Name: body.Name},
		)
	})
}

type itemInput struct {
	Amount     *string `json:"amount"`
	Unit       *Unit   `json:"unit"`
	ID         string  `json:"id"`
	Text       string  `json:"text"`
	Department string  `json:"department"`
}

func validateItem(w http.ResponseWriter, body *itemInput) bool {
	body.Text = strings.TrimSpace(body.Text)
	if body.Department == "" {
		body.Department = "other"
	}

	id, err := uuid.Parse(body.ID)
	if err != nil || id == uuid.Nil {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_item_id", nil)
		return false
	}

	body.ID = id.String()
	if !validText(body.Text, maxItemTextLength) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_item_text",
			map[string]int{"min": 1, "max": maxItemTextLength},
		)

		return false
	}

	if !validText(body.Department, maxDepartmentLength) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_department",
			map[string]int{"min": 1, "max": maxDepartmentLength},
		)

		return false
	}

	if !NormalizeAmount(body.Amount) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_amount",
			map[string]int{"max": MaxAmountLength},
		)

		return false
	}

	if body.Unit != nil && !body.Unit.Valid() {
		util.WriteAPIError(w, http.StatusBadRequest, "unsupported_unit", nil)
		return false
	}

	return true
}

func itemParams(body itemInput, listID string, timestamp int64) db.AddItemParams {
	first, size := utf8.DecodeRuneInString(body.Text)
	if unicode.IsLower(first) {
		body.Text = string(unicode.ToUpper(first)) + body.Text[size:]
	}

	return db.AddItemParams{
		ID: body.ID, ListID: listID, Text: body.Text, Department: body.Department,
		CreatedAt: timestamp, Amount: body.Amount, Unit: (*string)(body.Unit),
	}
}

func (h *Handler) addItem(w http.ResponseWriter, r *http.Request) {
	var body itemInput
	if !decode(w, r, &body) || !validateItem(w, &body) {
		return
	}

	ctx := r.Context()

	var mergedItemID string

	result, err := h.commitChange(r, func(q *db.Queries) error {
		var err error

		mergedItemID, err = addOrMergeItem(
			ctx, q, itemParams(body, r.PathValue("id"), now()),
		)

		return err
	})
	if err != nil {
		h.fail(w, err)
		return
	}

	h.respond(w, http.StatusOK, struct {
		List
		MergedItemID string `json:"mergedItemId,omitempty"`
	}{List: result, MergedItemID: mergedItemID})
}

func (h *Handler) addItems(w http.ResponseWriter, r *http.Request) {
	var items []itemInput
	if !decodeLimit(w, r, &items, 256<<10) {
		return
	}

	if len(items) == 0 || len(items) > 100 {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_item_batch", nil)
		return
	}

	ids := make(map[string]bool, len(items))
	for i := range items {
		if !validateItem(w, &items[i]) {
			return
		}

		id := items[i].ID
		if ids[id] {
			util.WriteAPIError(w, http.StatusBadRequest, "invalid_item_batch", nil)
			return
		}

		ids[id] = true
	}

	ctx := r.Context()
	h.mutate(w, r, func(q *db.Queries) error {
		timestamp := now()
		for _, item := range items {
			if _, err := addOrMergeItem(
				ctx,
				q,
				itemParams(item, r.PathValue("id"), timestamp),
			); err != nil {
				return err
			}
		}

		return nil
	})
}

// A field is either absent or carries a value; null is not a command to clear it.
// Unchecking is represented by checked:false, not a browser-authored timestamp.
type optional[T any] struct {
	set   bool
	value T
}

func (field *optional[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("field cannot be null")
	}

	field.set = true

	return json.Unmarshal(data, &field.value)
}

func (field optional[T]) pointer() *T {
	if !field.set {
		return nil
	}

	return &field.value
}

func (h *Handler) updateItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text       optional[string] `json:"text"`
		Department optional[string] `json:"department"`
		Checked    optional[bool]   `json:"checked"`
		Amount     nullable[string] `json:"amount"`
		Unit       nullable[Unit]   `json:"unit"`
	}
	if !decode(w, r, &body) {
		return
	}

	if body.Text.set {
		body.Text.value = strings.TrimSpace(body.Text.value)
	}

	if !body.Text.set && !body.Department.set && !body.Checked.set && !body.Amount.set &&
		!body.Unit.set {
		util.WriteAPIError(w, http.StatusBadRequest, "missing_item_changes", nil)

		return
	}

	if body.Text.set && !validText(body.Text.value, maxItemTextLength) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_item_text",
			map[string]int{"min": 1, "max": maxItemTextLength},
		)

		return
	}

	if body.Department.set && !validText(body.Department.value, maxDepartmentLength) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_department",
			map[string]int{"min": 1, "max": maxDepartmentLength},
		)

		return
	}

	if !NormalizeAmount(body.Amount.value) {
		util.WriteAPIError(
			w,
			http.StatusBadRequest,
			"invalid_amount",
			map[string]int{"max": MaxAmountLength},
		)

		return
	}

	if body.Unit.value != nil && !body.Unit.value.Valid() {
		util.WriteAPIError(w, http.StatusBadRequest, "unsupported_unit", nil)
		return
	}

	ctx := r.Context()

	h.mutate(w, r, func(q *db.Queries) error {
		var setAmount, setUnit int64
		if body.Amount.set {
			setAmount = 1
		}

		if body.Unit.set {
			setUnit = 1
		}

		var setChecked, checked int64
		if body.Checked.set {
			setChecked = 1
		}

		if body.Checked.value {
			checked = 1
		}

		return q.UpdateItem(
			ctx,
			db.UpdateItemParams{
				ID:         r.PathValue("itemID"),
				ListID:     r.PathValue("id"),
				Text:       body.Text.pointer(),
				Department: body.Department.pointer(),
				SetChecked: setChecked,
				SetAmount:  setAmount,
				Amount:     body.Amount.value,
				SetUnit:    setUnit,
				Unit:       (*string)(body.Unit.value),
				Checked:    checked,
				Now:        now(),
			},
		)
	})
}

func (h *Handler) deleteItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	h.mutate(w, r, func(q *db.Queries) error {
		return q.DeleteItem(
			ctx,
			db.DeleteItemParams{ID: r.PathValue("itemID"), ListID: r.PathValue("id"), Now: now()},
		)
	})
}

func (h *Handler) deleteChecked(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	h.mutate(w, r, func(q *db.Queries) error {
		return q.DeleteCheckedItems(
			ctx,
			db.DeleteCheckedItemsParams{ListID: r.PathValue("id"), Now: now()},
		)
	})
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	return decodeLimit(w, r, value, 16<<10)
}

func decodeLimit(w http.ResponseWriter, r *http.Request, value any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(value); err != nil {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_request", nil)
		return false
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		util.WriteAPIError(w, http.StatusBadRequest, "invalid_request", nil)
		return false
	}

	return true
}

func validText(value string, max int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= max
}
func now() int64 { return time.Now().Unix() }

func (h *Handler) respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(value); err != nil {
		h.log.Error("Write list response", "error", err)
	}
}

func (h *Handler) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		util.WriteAPIError(w, http.StatusNotFound, "list_or_item_unavailable", nil)
		return
	}

	h.log.Error("List operation failed", "error", err)
	util.WriteAPIError(w, http.StatusInternalServerError, "server_error", nil)
}

func (h *Handler) rollback(tx *sql.Tx) {
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		h.log.Error("Roll back list transaction", "error", err)
	}
}
