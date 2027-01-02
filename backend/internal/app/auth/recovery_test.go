package auth

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/herrnan/handlat/internal/app/auth/db"
	"github.com/herrnan/handlat/internal/app/database"
	"github.com/herrnan/handlat/internal/app/migrations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func recoveryFixture(t *testing.T) *Handler {
	t.Helper()

	conn, err := database.Open(t.Context(), ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, conn.Close()) })
	require.NoError(t, migrations.Up(conn))

	h, err := New(conn, "localhost", "http://localhost", slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	for _, id := range []string{"owner", "other"} {
		require.NoError(t, h.queries.InsertUser(t.Context(), db.InsertUserParams{
			ID: []byte(id), Name: id,
		}))
	}

	return h
}

func TestRecoveryCodeFormat(t *testing.T) {
	code, verifier, err := newRecoveryCode()

	require.NoError(t, err)
	require.Len(t, code, 29)

	normalized := strings.ToLower(strings.ReplaceAll(code, "-", " "))
	got, err := recoveryVerifier("  " + normalized + "\n")

	require.NoError(t, err)
	assert.Equal(t, verifier, got)

	_, err = recoveryVerifier("too short")
	require.ErrorIs(t, err, errRecoveryUnavailable)
}

func TestRecoveryRedemptionIsAtomic(t *testing.T) {
	h := recoveryFixture(t)
	ctx := t.Context()
	owner := []byte("owner")

	_, verifier, err := newRecoveryCode()
	require.NoError(t, err)
	require.NoError(t, h.queries.ReplaceRecoveryCode(ctx, db.ReplaceRecoveryCodeParams{
		UserID: owner, Verifier: verifier,
	}))

	original := db.InsertCredentialParams{ID: []byte("original"), UserID: owner, Data: "{}"}
	require.NoError(t, h.queries.InsertCredential(ctx, original))

	other := db.InsertCredentialParams{ID: []byte("other-key"), UserID: []byte("other"), Data: "{}"}
	require.ErrorIs(
		t,
		h.redeemRecovery(ctx, verifier, other, []byte("other-session")),
		errRecoveryUnavailable,
	)
	require.Error(t, h.redeemRecovery(ctx, verifier, original, []byte("failed-session")))

	recoverable, err := h.queries.GetRecoveryAccount(ctx, verifier)
	require.NoError(t, err)
	assert.Equal(t, owner, recoverable.ID)

	results := make(chan error, 2)

	for _, suffix := range []string{"A", "B"} {
		go func() {
			results <- h.redeemRecovery(ctx, verifier, db.InsertCredentialParams{
				ID: []byte("new-" + suffix), UserID: owner, Data: "{}",
			}, []byte("session-"+suffix))
		}()
	}

	successes := 0

	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, errRecoveryUnavailable)
		}
	}

	require.Equal(t, 1, successes)

	_, err = h.queries.GetRecoveryAccount(ctx, verifier)
	require.ErrorIs(t, err, sql.ErrNoRows)

	keys, err := h.queries.ListAccountCredentials(ctx, owner)
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.Contains(t, [][]byte{keys[0].ID, keys[1].ID}, original.ID)
}

func TestRecoveryAttemptScopeRetryAndRotation(t *testing.T) {
	h := recoveryFixture(t)
	ctx := t.Context()
	owner := []byte("owner")
	mux := http.NewServeMux()
	h.Register(mux)

	post := func(path string, body []byte, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()

		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}

		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)

		if strings.HasPrefix(path, "/auth/recover") {
			require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		}

		return w
	}
	session := func(id []byte) *http.Cookie {
		t.Helper()

		raw, hash, err := newToken()
		require.NoError(t, err)
		require.NoError(t, h.queries.InsertSession(ctx, db.InsertSessionParams{
			TokenHash: hash, UserID: id, ExpiresAt: time.Now().Add(time.Hour).Unix(),
		}))

		return &http.Cookie{Name: sessionCookie, Value: raw}
	}

	require.Equal(t, http.StatusUnauthorized, post("/auth/recovery-code/begin", nil).Code)

	ownerSession, otherSession := session(owner), session([]byte("other"))
	setup := post("/auth/recovery-code/begin", nil, ownerSession)
	require.Equal(t, http.StatusOK, setup.Code)
	setupCookies := setup.Result().Cookies()
	require.Len(t, setupCookies, 1)
	require.Equal(t, recoveryCodePath, setupCookies[0].Path)
	assert.True(t, setupCookies[0].HttpOnly && setupCookies[0].Secure)

	crossAccount := post("/auth/recovery-code/finish", nil, otherSession, setupCookies[0])
	assert.Equal(t, http.StatusBadRequest, crossAccount.Code)
	assert.Contains(t, crossAccount.Body.String(), "sign_in_expired")

	crossPurpose := post("/auth/login/finish", nil, setupCookies[0])
	assert.Equal(t, http.StatusBadRequest, crossPurpose.Code)
	assert.Contains(t, crossPurpose.Body.String(), "sign_in_expired")

	code, verifier, err := newRecoveryCode()
	require.NoError(t, err)
	require.NoError(t, h.queries.ReplaceRecoveryCode(ctx, db.ReplaceRecoveryCodeParams{
		UserID: owner, Verifier: verifier,
	}))

	body, err := json.Marshal(map[string]string{"code": code})
	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, post("/auth/recover/begin", body, otherSession).Code)

	begin := post("/auth/recover/begin", body)
	require.Equal(t, http.StatusOK, begin.Code)
	require.False(t, strings.Contains(begin.Body.String(), code))
	attempts := begin.Result().Cookies()
	require.Len(t, attempts, 1)
	require.Equal(t, recoveryPath, attempts[0].Path)
	assert.True(t, attempts[0].HttpOnly && attempts[0].Secure)

	badPasskey := post("/auth/recover/finish", []byte("{}"), attempts[0])
	assert.Equal(t, http.StatusBadRequest, badPasskey.Code)
	assert.Contains(t, badPasskey.Body.String(), "passkey_verification_failed")

	replay := post("/auth/recover/finish", []byte("{}"), attempts[0])
	assert.Contains(t, replay.Body.String(), "recovery_expired")

	retry := post("/auth/recover/begin", body)
	require.Equal(t, http.StatusOK, retry.Code)
	attempts = retry.Result().Cookies()
	require.Len(t, attempts, 1)

	_, replacement, err := newRecoveryCode()
	require.NoError(t, err)
	require.NoError(t, h.queries.ReplaceRecoveryCode(ctx, db.ReplaceRecoveryCodeParams{
		UserID: owner, Verifier: replacement,
	}))

	stale := post("/auth/recover/finish", []byte("{}"), attempts[0])
	assert.Contains(t, stale.Body.String(), "recovery_code_invalid")
	assert.Equal(t, http.StatusBadRequest, post("/auth/recover/begin", body).Code)

	h.recoveryLimit = rate.NewLimiter(0, 0)
	limited := post("/auth/recover/begin", body)
	assert.Equal(t, http.StatusTooManyRequests, limited.Code)
	assert.NotEmpty(t, limited.Header().Get("Retry-After"))
}
