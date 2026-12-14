package gateway

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/danielgtaylor/huma/v2"

	usersv1 "github.com/benjsicam/fullstack-react-golang-rest-microservices/gen/blog/users/v1"
)

// userOf is the account a valid access token belongs to: a token that is missing, invalid, expired or of a revoked
// version (see Auth), or whose account no longer exists, is refused with 401.
func (g *Gateway) userOf(ctx context.Context, token string) (*usersv1.User, error) {
	userID, err := g.auth.VerifyAccessToken(ctx, token)
	if errors.Is(err, errInvalidToken) {
		return nil, unauthenticated()
	}

	if err != nil {
		return nil, err
	}

	response, err := g.clients.Users.GetUser(ctx, &usersv1.GetUserRequest{Id: userID})
	if isNotFound(err) {
		return nil, unauthenticated()
	}

	return response.GetUser(), err
}

// currentUser is the signed-in user, for the operations that need one.
func (g *Gateway) currentUser(ctx context.Context) (*usersv1.User, error) {
	return g.userOf(ctx, exchangeOf(ctx).cookie(AccessTokenCookie))
}

// viewer is the signed-in user, or nil, for the operations that anyone may call but that show the signed-in user
// more (their own drafts). A request whose access token is invalid or expired is answered 401, as on a private
// operation, so that the client refreshes its session rather than seeing less than it should.
func (g *Gateway) viewer(ctx context.Context) (*usersv1.User, error) {
	token := exchangeOf(ctx).cookie(AccessTokenCookie)
	if token == "" {
		return nil, nil
	}

	return g.userOf(ctx, token)
}

// currentSession is the session of the refresh token cookie: a token that is missing, invalid, expired, without a
// session, of a revoked version, or whose account no longer exists, is refused with 401. Whether it is still its
// session's current token is checked when it is used.
func (g *Gateway) currentSession(ctx context.Context) (*refreshSession, error) {
	claims, err := g.auth.verifyRefreshToken(ctx, exchangeOf(ctx).cookie(RefreshTokenCookie))
	if errors.Is(err, errInvalidToken) {
		return nil, unauthenticated()
	}

	if err != nil {
		return nil, err
	}

	response, err := g.clients.Users.GetUser(ctx, &usersv1.GetUserRequest{Id: claims.Subject})
	if isNotFound(err) {
		return nil, unauthenticated()
	}

	if err != nil {
		return nil, err
	}

	user := toUser(response.GetUser())

	return &refreshSession{User: &user, Session: claims.Session, TokenID: claims.ID, Version: claims.Version}, nil
}

// setSession gives the response the cookies of a session.
func (g *Gateway) setSession(ctx context.Context, tokens sessionTokens) {
	setAuthCookies(exchangeOf(ctx).writer, tokens, g.config.Environment.IsProduction())
}

// clientIP is the address of the client (see TrustProxy).
func clientIP(ctx context.Context) string { return exchangeOf(ctx).clientIP }

type userKey struct{}

// requestUser is the signed-in user of the request, or nil (see authenticate).
func requestUser(ctx context.Context) *usersv1.User {
	user, _ := ctx.Value(userKey{}).(*usersv1.User)

	return user
}

// authenticate checks the access token of an operation's request before its parameters and body are read, so that
// a request without a valid session is answered 401 whatever else is wrong with it. With optional, a request without
// an access token goes through as anonymous.
func (g *Gateway) authenticate(optional bool) func(huma.Context, func(huma.Context)) {
	return func(hctx huma.Context, next func(huma.Context)) {
		ctx := hctx.Context()

		var (
			user *usersv1.User
			err  error
		)

		if optional {
			user, err = g.viewer(ctx)
		} else {
			user, err = g.currentUser(ctx)
		}

		if err != nil {
			writeHumaError(hctx, mask(ctx, g.logger, err, hctx.Operation().Path))

			return
		}

		next(huma.WithValue(hctx, userKey{}, user))
	}
}

// writeHumaError answers an error from an operation's middleware.
func writeHumaError(hctx huma.Context, apiErr *Error) {
	for name, values := range apiErr.headers {
		for _, value := range values {
			hctx.AppendHeader(name, value)
		}
	}

	hctx.SetHeader("Content-Type", "application/json; charset=utf-8")
	hctx.SetStatus(apiErr.StatusCode)
	_ = json.NewEncoder(hctx.BodyWriter()).Encode(apiErr)
}
