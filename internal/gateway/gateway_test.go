package gateway

import (
	"encoding/json"
	"reflect"

	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestGateway(t *testing.T, configure ...func(*Config)) (*Gateway, *miniredis.Miniredis) {
	t.Helper()

	store := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: store.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	config := Config{
		Environment:        "test",
		AccessTokenSecret:  "access",
		RefreshTokenSecret: "refresh",
		JWTIssuer:          "issuer",
		JWTAudience:        "audience",
		PasswordResetURL:   "https://blog.example.com/reset-password?lang=en",
	}

	for _, f := range configure {
		f(&config)
	}

	g, err := New(config, slog.New(slog.DiscardHandler), client, Clients{})
	require.NoError(t, err)

	return g, store
}

func TestParseWhere(t *testing.T) {
	g, _ := newTestGateway(t)

	where, err := parseWhere[PostWhereInput](g, `{"OR":[{"title":{"contains":"go","mode":"insensitive"}},{"published":{"equals":true}}]}`)
	require.NoError(t, err)
	assert.Len(t, where["OR"], 2)

	for raw, message := range map[string]string{
		`{"secret":{"equals":1}}`:    "unexpected property",
		`{"title":{"mode":"other"}}`: "expected value to be one of",
		`{"id":{"equals":"x"}}`:      "uuid",
		`not json`:                   "where must be a JSON value.",
		`{"AND":[{"AND":[{"AND":[{"AND":[{"AND":[{"AND":[{"title":{"not":{"not":{"equals":"x"}}}}]}]}]}]}]}]}`: "nest deeper",
	} {
		_, err := parseWhere[PostWhereInput](g, raw)

		var apiErr *Error
		require.ErrorAs(t, err, &apiErr, raw)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		assert.Contains(t, apiErr.Error(), message, raw)
	}

	where, err = parseWhere[PostWhereInput](g, "")
	require.NoError(t, err)
	assert.Nil(t, where)
}

func TestParseOrderBy(t *testing.T) {
	g, _ := newTestGateway(t)

	orderBy, err := parseOrderBy[UserOrderByInput](g, `[{"name":"asc","age":"desc"},{"id":"asc"}]`)
	require.NoError(t, err)
	assert.JSONEq(t, `[{"name":"asc"},{"age":"desc"},{"id":"asc"}]`, orderBy)

	// Keys keep the client's order, whatever their alphabetical order
	orderBy, err = parseOrderBy[UserOrderByInput](g, `[{"version":"desc","age":"asc"}]`)
	require.NoError(t, err)
	assert.Equal(t, `[{"version":"desc"},{"age":"asc"}]`, orderBy)

	_, err = parseOrderBy[UserOrderByInput](g, `[{"email":"asc"}]`)
	require.Error(t, err)
}

func TestAndAndSearch(t *testing.T) {
	assert.Empty(t, and(nil, search("title", "")))
	assert.JSONEq(t, `{"title":{"contains":"go","mode":"insensitive"}}`, and(search("title", "go")))
	assert.JSONEq(t, `{"AND":[{"authorId":"a"},{"title":{"contains":"go","mode":"insensitive"}}]}`, and(Where{"authorId": "a"}, search("title", "go")))
}

func TestPageParams(t *testing.T) {
	query, err := PageParams{First: 10, After: "c"}.query("", "")
	require.NoError(t, err)
	assert.Equal(t, int32(10), query.GetPageSize())
	assert.Equal(t, "c", query.GetAfter())

	query, err = PageParams{Last: 5, Before: "c"}.query("", "")
	require.NoError(t, err)
	assert.Equal(t, "c", query.GetBefore())

	for _, params := range []PageParams{{First: 1, Last: 1}, {Last: 1}, {After: "a", Before: "b"}, {First: 1, Before: "b"}} {
		_, err := params.query("", "")
		assert.ErrorContains(t, err, MsgPageArgsMixed)
	}
}

func TestTrustProxy(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.2:1234"
	request.Header.Set("X-Forwarded-For", "203.0.113.9, 198.51.100.7")

	for value, want := range map[string]string{
		"":                        "10.0.0.2",
		"false":                   "10.0.0.2",
		"true":                    "203.0.113.9",
		"1":                       "198.51.100.7",
		"2":                       "203.0.113.9",
		"5":                       "203.0.113.9",
		"10.0.0.0/8":              "198.51.100.7",
		"10.0.0.0/8,198.51.100.7": "203.0.113.9",
		"::ffff:10.0.0.0/104":     "198.51.100.7",
	} {
		trust, err := ParseTrustProxy(value)
		require.NoError(t, err)
		assert.Equal(t, want, trust.ClientIP(request), value)
	}

	_, err := ParseTrustProxy("not-an-address")
	require.Error(t, err)

	// A forwarded entry that is not an address ends the walk at the hop that sent it
	malformed := httptest.NewRequest(http.MethodGet, "/", nil)
	malformed.RemoteAddr = "10.0.0.2:1234"
	malformed.Header.Set("X-Forwarded-For", "203.0.113.9, not-an-address")

	trust, err := ParseTrustProxy("10.0.0.0/8")
	require.NoError(t, err)
	assert.Equal(t, "10.0.0.2", trust.ClientIP(malformed))
}

func TestCSRF(t *testing.T) {
	for _, tc := range []struct {
		method, contentType, header string
		passes                      bool
	}{
		{http.MethodGet, "", "", true},
		{http.MethodPost, "application/json; charset=utf-8", "", true},
		{http.MethodPost, "", "1", true},
		{http.MethodPost, "application/x-www-form-urlencoded", "", false},
		{http.MethodDelete, "text/plain", "", false},
	} {
		request := httptest.NewRequest(tc.method, "/", nil)
		if tc.contentType != "" {
			request.Header.Set("Content-Type", tc.contentType)
		}

		if tc.header != "" {
			request.Header.Set(CSRFHeader, tc.header)
		}

		assert.Equal(t, tc.passes, PassesCSRFCheck(request), tc)
	}
}

func TestCORS(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	call := func(origins []string, origin string) http.Header {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		request.Header.Set("Origin", origin)

		recorder := httptest.NewRecorder()
		withCORS(origins, ok).ServeHTTP(recorder, request)

		return recorder.Header()
	}

	assert.Equal(t, "https://app.example", call([]string{"https://app.example"}, "https://app.example").Get("Access-Control-Allow-Origin"))
	assert.Empty(t, call([]string{"https://app.example"}, "https://evil.example").Get("Access-Control-Allow-Origin"))
	// No origins configured is none allowed, not all
	assert.Empty(t, call(nil, "https://evil.example").Get("Access-Control-Allow-Origin"))
	assert.Empty(t, call(nil, "https://evil.example").Get("Access-Control-Allow-Credentials"))
}

func TestParseOrigins(t *testing.T) {
	assert.Equal(t, []string{"https://a.example", "http://localhost:5173"}, ParseOrigins(" https://a.example/ ,, http://localhost:5173"))
	assert.Empty(t, ParseOrigins(""))
}

func TestSessions(t *testing.T) {
	g, store := newTestGateway(t)
	ctx := context.Background()

	tokens, err := g.auth.StartSession(ctx, "user-1", 0)
	require.NoError(t, err)

	userID, err := g.auth.VerifyAccessToken(ctx, tokens.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, "user-1", userID)

	// A refresh token is not an access token
	_, err = g.auth.VerifyAccessToken(ctx, tokens.RefreshToken)
	require.ErrorIs(t, err, errInvalidToken)

	claims, err := g.auth.verifyRefreshToken(ctx, tokens.RefreshToken)
	require.NoError(t, err)

	session := &refreshSession{User: &User{ID: "user-1"}, Session: claims.Session, TokenID: claims.ID, Version: claims.Version}

	rotated, ok, err := g.auth.RotateSession(ctx, session)
	require.NoError(t, err)
	require.True(t, ok)
	assert.NotEqual(t, tokens.RefreshToken, rotated.RefreshToken)

	// The first token used again: the session ends
	_, ok, err = g.auth.RotateSession(ctx, session)
	require.NoError(t, err)
	assert.False(t, ok)
	assert.False(t, store.Exists(redisKey(refreshSessionPrefix, claims.Session)))

	// Revoking every session invalidates the tokens issued before
	require.NoError(t, g.auth.RevokeSessions(ctx, "user-1"))

	_, err = g.auth.VerifyAccessToken(ctx, rotated.AccessToken)
	require.ErrorIs(t, err, errInvalidToken)

	// Logout ends the session of a token, and ignores an invalid one
	fresh, err := g.auth.StartSession(ctx, "user-1", 1)
	require.NoError(t, err)

	freshClaims, err := g.auth.verifyRefreshToken(ctx, fresh.RefreshToken)
	require.NoError(t, err)
	require.NoError(t, g.auth.EndSession(ctx, fresh.RefreshToken))
	require.NoError(t, g.auth.EndSession(ctx, "garbage"))
	assert.False(t, store.Exists(redisKey(refreshSessionPrefix, freshClaims.Session)))
}

func TestExpiredToken(t *testing.T) {
	g, _ := newTestGateway(t)
	g.auth.now = func() time.Time { return time.Now().Add(-time.Hour) }

	tokens, err := g.auth.StartSession(context.Background(), "user-1", 0)
	require.NoError(t, err)

	_, err = g.auth.VerifyAccessToken(context.Background(), tokens.AccessToken)
	require.ErrorIs(t, err, errInvalidToken)

	// The refresh token outlives the access token: that is what it is for
	_, err = g.auth.verifyRefreshToken(context.Background(), tokens.RefreshToken)
	require.NoError(t, err)
}

func TestRateLimiter(t *testing.T) {
	g, store := newTestGateway(t)
	ctx := context.Background()

	for range RateLimits[ForgotPasswordPerAccount].Limit {
		require.NoError(t, g.limiter.Consume(ctx, Hit{ForgotPasswordPerAccount, "a"}))
	}

	err := g.limiter.Consume(ctx, Hit{ForgotPasswordPerAccount, "a"})

	var apiErr *Error
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
	assert.Equal(t, "3600", apiErr.GetHeaders().Get("Retry-After"))

	// Reservations: all or nothing, given back on release
	hits := []Hit{{LoginFailuresPerAccountAndIP, "a:ip"}, {LoginFailuresPerAccount, "a"}}
	require.NoError(t, g.limiter.Reserve(ctx, hits...))
	require.NoError(t, g.limiter.Release(ctx, hits...))

	count, err := store.Get(g.limiter.key(hits[1]))
	require.NoError(t, err)
	assert.Equal(t, "0", count)

	for range RateLimits[LoginFailuresPerAccountAndIP].Limit {
		require.NoError(t, g.limiter.Reserve(ctx, hits...))
	}

	require.Error(t, g.limiter.Reserve(ctx, hits...))

	count, _ = store.Get(g.limiter.key(hits[1]))
	assert.Equal(t, "10", count, "a refused reservation counts nothing")

	require.NoError(t, g.limiter.Reset(ctx, hits...))
	require.NoError(t, g.limiter.Reserve(ctx, hits...))
}

func TestPasswordResets(t *testing.T) {
	g, _ := newTestGateway(t)
	ctx := context.Background()

	link, err := g.resets.Create(ctx, "user-1")
	require.NoError(t, err)
	assert.Contains(t, link, "https://blog.example.com/reset-password?lang=en&token=user-1.")

	token := link[len("https://blog.example.com/reset-password?lang=en&token="):]

	claim, err := g.resets.Consume(ctx, token)
	require.NoError(t, err)
	require.NotNil(t, claim)
	assert.Equal(t, "user-1", claim.UserID)

	// Used: it works once, unless restored
	again, err := g.resets.Consume(ctx, token)
	require.NoError(t, err)
	assert.Nil(t, again)

	require.NoError(t, g.resets.Restore(ctx, claim))

	claim, err = g.resets.Consume(ctx, token)
	require.NoError(t, err)
	require.NotNil(t, claim)
	require.NoError(t, g.resets.Discard(ctx, claim))
	require.NoError(t, g.resets.Restore(ctx, claim))

	again, err = g.resets.Consume(ctx, token)
	require.NoError(t, err)
	assert.Nil(t, again, "a discarded token cannot be restored")

	for _, invalid := range []string{"", "nodot", ".x", "user-1.forged"} {
		claim, err := g.resets.Consume(ctx, invalid)
		require.NoError(t, err)
		assert.Nil(t, claim, invalid)
	}
}

func TestPasswords(t *testing.T) {
	passwords := &Passwords{}

	_, err := passwords.Hash("short")
	require.ErrorContains(t, err, MsgPasswordTooShort)

	hash, err := passwords.Hash("long enough")
	require.NoError(t, err)
	assert.True(t, passwords.Compare("long enough", hash))
	assert.False(t, passwords.Compare("other", hash))
	assert.False(t, passwords.Compare("long enough", passwords.Dummy()))
}

func TestParsePasswordResetURL(t *testing.T) {
	_, err := ParsePasswordResetURL("https://example.com/reset")
	require.NoError(t, err)

	for _, invalid := range []string{"", "not a url", "ftp://example.com/reset", "/reset"} {
		_, err := ParsePasswordResetURL(invalid)
		require.Error(t, err, invalid)
	}
}

func TestErrors(t *testing.T) {
	g, _ := newTestGateway(t)

	for path, status := range map[string]int{"/nope": http.StatusNotFound, "/healthz": http.StatusOK} {
		recorder := httptest.NewRecorder()
		g.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, status, recorder.Code, path)
		assert.NotEmpty(t, recorder.Header().Get("X-Request-Id"))
		assert.Equal(t, "nosniff", recorder.Header().Get("X-Content-Type-Options"))
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodDelete, "/healthz", nil)
	request.Header.Set(CSRFHeader, "1")
	g.ServeHTTP(recorder, request)
	assert.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
	assert.Equal(t, "GET", recorder.Header().Get("Allow"))

	// An unauthenticated request is answered 401 before its parameters are checked
	recorder = httptest.NewRecorder()
	g.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/users?first=0", nil))
	assert.Equal(t, http.StatusUnauthorized, recorder.Code)
	assert.JSONEq(t, `{"statusCode":401,"code":"UNAUTHENTICATED","message":"Unauthorized"}`, recorder.Body.String())
}

func TestUpdateProfileValidation(t *testing.T) {
	g, _ := newTestGateway(t)

	// Validation runs after the session check, so a request without one stops at 401: check the schema directly
	registry := g.OpenAPI().Components.Schemas
	schema := registry.Schema(reflect.TypeFor[UpdateProfileInput](), true, "")

	for body, valid := range map[string]bool{`{"age":null}`: true, `{"age":3}`: true, `{"age":-1}`: false, `{"name":""}`: false, `{"x":1}`: false} {
		var value any
		require.NoError(t, json.Unmarshal([]byte(body), &value))

		result := &huma.ValidateResult{}
		huma.Validate(registry, schema, huma.NewPathBuffer([]byte{}, 0), huma.ModeWriteToServer, value, result)
		assert.Equal(t, valid, len(result.Errors) == 0, body)
	}
}
