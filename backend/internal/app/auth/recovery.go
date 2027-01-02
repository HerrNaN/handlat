package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/herrnan/handlat/internal/app/auth/db"
	"github.com/herrnan/handlat/internal/util"
)

const (
	recoveryCodePath  = "/api/auth/recovery-code"
	recoveryPath      = "/api/auth/recover"
	recoveryCookie    = "laga_recovery"
	recoveryCodeBytes = 15
)

var (
	recoveryEncoding = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").
				WithPadding(base32.NoPadding)
	errRecoveryUnavailable = errors.New("recovery code is unavailable")
)

func newRecoveryCode() (string, []byte, error) {
	var raw [recoveryCodeBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", nil, err
	}

	// Six groups of four characters, carrying 120 random bits.
	encoded := recoveryEncoding.EncodeToString(raw[:])
	groups := make([]string, 0, 6)

	for i := 0; i < len(encoded); i += 4 {
		groups = append(groups, encoded[i:i+4])
	}

	verifier := sha256.Sum256(raw[:])

	return strings.Join(groups, "-"), verifier[:], nil
}

func recoveryVerifier(code string) ([]byte, error) {
	normalized := strings.Map(func(r rune) rune {
		switch {
		case r == '-' || unicode.IsSpace(r):
			return -1
		case r == 'o' || r == 'O':
			return '0'
		case r == 'i' || r == 'I' || r == 'l' || r == 'L':
			return '1'
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		default:
			return r
		}
	}, code)

	raw, err := recoveryEncoding.DecodeString(normalized)
	if err != nil || len(normalized) != 24 || len(raw) != recoveryCodeBytes {
		return nil, errRecoveryUnavailable
	}

	verifier := sha256.Sum256(raw)

	return verifier[:], nil
}

func (h *Handler) registerRecovery(mux *http.ServeMux) {
	mux.Handle("GET /auth/recovery-code", h.RequireSession(http.HandlerFunc(h.recoveryCodeStatus)))
	mux.Handle(
		"POST /auth/recovery-code/begin",
		h.RequireSession(http.HandlerFunc(h.beginRecoveryCode)),
	)
	mux.Handle(
		"POST /auth/recovery-code/finish",
		h.RequireSession(http.HandlerFunc(h.finishRecoveryCode)),
	)
	mux.Handle("POST /auth/recover/begin", h.signedOutRecovery(h.beginRecovery))
	mux.Handle("POST /auth/recover/finish", h.signedOutRecovery(h.finishRecovery))
}

func (h *Handler) signedOutRecovery(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		_, err := h.sessionAccount(r)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			next(w, r)
		case err != nil:
			h.fail(w, "load session for recovery", err)
		default:
			util.WriteAPIError(w, http.StatusConflict, "recovery_sign_out_required", nil)
		}
	})
}

func (h *Handler) recoveryCodeStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	ctx := r.Context()
	id := UserID(ctx)

	ready, err := h.queries.HasRecoveryCode(ctx, id)
	if err != nil {
		h.fail(w, "load recovery code status", err)
		return
	}

	passkeys, err := h.queries.ListAccountCredentials(ctx, id)
	if err != nil {
		h.fail(w, "list account passkeys", err)
		return
	}

	dates := make([]*int64, 0, len(passkeys))
	for _, key := range passkeys {
		dates = append(dates, key.CreatedAt)
	}

	h.writeJSON(w, http.StatusOK, struct {
		Ready    bool     `json:"ready"`
		Passkeys []*int64 `json:"passkeys"`
	}{ready, dates}, "write recovery status")
}

func recoveryCodeScope(r *http.Request) string {
	// The recovery code endpoints require this cookie through RequireSession.
	cookie, _ := r.Cookie(sessionCookie)

	return recoveryCodePath + "\x00" + cookie.Value
}

func (h *Handler) beginRecoveryCode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.beginPasskey(w, r, recoveryCodePath, recoveryCodeScope(r))
}

func (h *Handler) finishRecoveryCode(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)

	id := h.confirmPasskey(w, r, recoveryCodePath, recoveryCodeScope(r))
	if id == nil {
		return
	}

	code, verifier, err := newRecoveryCode()
	if err != nil {
		h.fail(w, "generate recovery code", err)
		return
	}

	err = h.queries.ReplaceRecoveryCode(r.Context(), db.ReplaceRecoveryCodeParams{
		UserID: id, Verifier: verifier,
	})
	if err != nil {
		h.fail(w, "save recovery code", err)
		return
	}

	h.writeJSON(w, http.StatusOK, struct {
		Code string `json:"code"`
	}{code}, "write new recovery code")
}

func (h *Handler) beginRecovery(w http.ResponseWriter, r *http.Request) {
	// A process-wide limit works behind the ingress without trusting client-supplied addresses.
	if !h.recoveryLimit.Allow() {
		w.Header().Set("Retry-After", "1")
		util.WriteAPIError(w, http.StatusTooManyRequests, "recovery_throttled", nil)

		return
	}

	var input struct {
		Code string `json:"code"`
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
	decoder.DisallowUnknownFields()

	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_code_invalid", nil)
		return
	}

	verifier, err := recoveryVerifier(input.Code)
	if err != nil {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_code_invalid", nil)
		return
	}

	ctx := r.Context()

	account, err := h.queries.GetRecoveryAccount(ctx, verifier)
	if errors.Is(err, sql.ErrNoRows) {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_code_invalid", nil)
		return
	}

	if err != nil {
		h.fail(w, "look up recovery account", err)
		return
	}

	keys, err := h.queries.ListAccountCredentials(ctx, account.ID)
	if err != nil {
		h.fail(w, "load passkeys for recovery", err)
		return
	}

	excluded := make([]protocol.CredentialDescriptor, 0, len(keys))
	for _, key := range keys {
		excluded = append(excluded, protocol.CredentialDescriptor{
			Type: protocol.PublicKeyCredentialType, CredentialID: key.ID,
		})
	}

	options, ceremony, err := h.wa.BeginRegistration(
		user{id: account.ID, name: account.Name},
		webauthn.WithExclusions(excluded),
		webauthn.WithExtensions(webauthn.WithExtensionCredProps()),
		webauthn.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired),
	)
	if err != nil {
		h.fail(w, "begin recovery registration", err)
		return
	}

	token, hash, err := newToken()
	if err != nil {
		h.fail(w, "generate recovery attempt", err)
		return
	}

	ceremonyJSON, err := json.Marshal(ceremony)
	if err != nil {
		h.fail(w, "encode recovery ceremony", err)
		return
	}

	if err := h.queries.PruneRecoveryAttempts(ctx); err != nil {
		h.fail(w, "prune recovery attempts", err)
		return
	}

	err = h.queries.InsertRecoveryAttempt(ctx, db.InsertRecoveryAttemptParams{
		TokenHash: hash, Verifier: verifier,
		Ceremony: string(ceremonyJSON), ExpiresAt: time.Now().Add(registrationTTL).Unix(),
	})
	if err != nil {
		h.fail(w, "save recovery attempt", err)
		return
	}

	h.cookie(w, recoveryCookie, token, recoveryPath, registrationTTL)
	h.writeJSON(w, http.StatusOK, options.Response, "write recovery options")
}

func (h *Handler) finishRecovery(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(recoveryCookie)
	if err != nil {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_expired", nil)
		return
	}

	hash, err := tokenHash(cookie.Value)
	if err != nil {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_expired", nil)
		return
	}

	ctx := r.Context()
	attempt, err := h.queries.PopRecoveryAttempt(ctx, hash)
	h.cookie(w, recoveryCookie, "", recoveryPath, -time.Second)

	if errors.Is(err, sql.ErrNoRows) {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_expired", nil)
		return
	}

	if err != nil {
		h.fail(w, "consume recovery attempt", err)
		return
	}

	account, err := h.queries.GetRecoveryAccount(ctx, attempt.Verifier)
	if errors.Is(err, sql.ErrNoRows) {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_code_invalid", nil)
		return
	}

	if err != nil {
		h.fail(w, "load recovery account", err)
		return
	}

	var ceremony webauthn.SessionData
	if err := json.Unmarshal([]byte(attempt.Ceremony), &ceremony); err != nil {
		h.fail(w, "decode recovery attempt", err)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 128<<10)

	u := user{id: account.ID, name: account.Name}

	credential, err := h.wa.FinishRegistration(u, ceremony, r)
	if err != nil {
		util.WriteAPIError(w, http.StatusBadRequest, "passkey_verification_failed", nil)
		return
	}

	credentialJSON, err := json.Marshal(credential)
	if err != nil {
		h.fail(w, "encode recovery credential", err)
		return
	}

	token, sessionHash, err := newToken()
	if err != nil {
		h.fail(w, "generate recovery session", err)
		return
	}

	err = h.redeemRecovery(ctx, attempt.Verifier, db.InsertCredentialParams{
		ID: credential.ID, UserID: account.ID, Data: string(credentialJSON),
	}, sessionHash)
	if errors.Is(err, errRecoveryUnavailable) {
		util.WriteAPIError(w, http.StatusBadRequest, "recovery_code_invalid", nil)
		return
	}

	if err != nil {
		h.fail(w, "complete recovery", err)
		return
	}

	h.cookie(w, sessionCookie, token, "/", sessionTTL)
	h.writeAccount(w, http.StatusOK, account.ID, account.Name, account.RecipesEnabled == 1)
}

func (h *Handler) redeemRecovery(
	ctx context.Context,
	verifier []byte,
	credential db.InsertCredentialParams,
	sessionHash []byte,
) error {
	tx, err := h.dbConn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer h.rollback(tx)

	queries := h.queries.WithTx(tx)

	// A replacement or another redemption may have won during verification.
	changed, err := queries.ConsumeRecoveryCode(ctx, db.ConsumeRecoveryCodeParams{
		UserID: credential.UserID, Verifier: verifier,
	})
	if err != nil {
		return err
	}

	if changed == 0 {
		return errRecoveryUnavailable
	}

	if err := queries.InsertCredential(ctx, credential); err != nil {
		return err
	}

	err = queries.InsertSession(ctx, db.InsertSessionParams{
		TokenHash: sessionHash, UserID: credential.UserID,
		ExpiresAt: time.Now().Add(sessionTTL).Unix(),
	})
	if err != nil {
		return err
	}

	return tx.Commit()
}
