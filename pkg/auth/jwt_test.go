package auth_test

import (
	"context"
	"testing"
	"time"

	"linked-clone/internal/domain/entities"
	"linked-clone/pkg/auth"
	"linked-clone/test/fakes"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secret = "test-secret"

func newService(t *testing.T) (auth.JWTService, *fakes.Store) {
	t.Helper()
	store := fakes.NewStore()
	user := &entities.User{Email: "alice@example.com", Username: "alice"}
	require.NoError(t, fakes.UserRepository{Store: store}.Create(context.Background(), user))
	return auth.NewJWTService(secret, 1, fakes.SessionRepository{Store: store}), store
}

func sign(t *testing.T, method jwt.SigningMethod, key interface{}, tokenType string, expiry time.Time) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, auth.JWTClaims{
		UserID: 1, TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(expiry)},
	}).SignedString(key)
	require.NoError(t, err)
	return token
}

func TestGeneratedAccessTokenCarriesTheIdentity(t *testing.T) {
	service, _ := newService(t)

	tokens, err := service.GenerateTokens(context.Background(), 1, "alice@example.com", "alice", "agent", "::1")
	require.NoError(t, err)

	claims, err := service.ValidateToken(tokens.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, uint(1), claims.UserID)
	assert.Equal(t, "alice@example.com", claims.Email)
	assert.Equal(t, "alice", claims.Username)
	assert.Equal(t, tokens.SessionID, claims.SessionID)

	_, err = service.ValidateToken(tokens.RefreshToken)
	assert.Error(t, err, "a refresh token is not an access token")
}

func TestValidateTokenRejectsForgedAndExpiredTokens(t *testing.T) {
	service, _ := newService(t)
	later, earlier := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)

	_, err := service.ValidateToken(sign(t, jwt.SigningMethodHS256, []byte(secret), "access", later))
	require.NoError(t, err, "the control token must be valid")

	for name, token := range map[string]string{
		"expired":      sign(t, jwt.SigningMethodHS256, []byte(secret), "access", earlier),
		"wrong secret": sign(t, jwt.SigningMethodHS256, []byte("other"), "access", later),
		"wrong type":   sign(t, jwt.SigningMethodHS256, []byte(secret), "refresh", later),
		"alg none":     sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, "access", later),
		"garbage":      "a.b.c",
	} {
		_, err := service.ValidateToken(token)
		assert.Error(t, err, name)
	}
}

func TestRefreshAccessToken(t *testing.T) {
	ctx := context.Background()
	service, store := newService(t)
	tokens, err := service.GenerateTokens(ctx, 1, "alice@example.com", "alice", "agent", "")
	require.NoError(t, err)

	refreshed, err := service.RefreshAccessToken(ctx, tokens.RefreshToken, "agent", "")
	require.NoError(t, err)
	assert.NotEqual(t, tokens.AccessToken, refreshed.AccessToken)
	claims, err := service.ValidateToken(refreshed.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", claims.Email)

	store.Sessions[tokens.SessionID].ExpiresAt = time.Now().Add(-time.Minute)
	_, err = service.RefreshAccessToken(ctx, tokens.RefreshToken, "agent", "")
	assert.Error(t, err, "expired session")

	_, err = service.RefreshAccessToken(ctx, "unknown", "agent", "")
	assert.Error(t, err, "unknown token")
}

func TestRevokedSessionsCannotBeRefreshed(t *testing.T) {
	ctx := context.Background()
	service, _ := newService(t)
	phone, err := service.GenerateTokens(ctx, 1, "alice@example.com", "alice", "phone", "")
	require.NoError(t, err)
	laptop, err := service.GenerateTokens(ctx, 1, "alice@example.com", "alice", "laptop", "")
	require.NoError(t, err)

	require.NoError(t, service.RevokeRefreshToken(ctx, phone.RefreshToken))
	_, err = service.RefreshAccessToken(ctx, phone.RefreshToken, "phone", "")
	assert.Error(t, err)
	_, err = service.RefreshAccessToken(ctx, laptop.RefreshToken, "laptop", "")
	assert.NoError(t, err, "other sessions stay active")

	require.NoError(t, service.RevokeUserSessions(ctx, 1))
	_, err = service.RefreshAccessToken(ctx, laptop.RefreshToken, "laptop", "")
	assert.Error(t, err)
}
