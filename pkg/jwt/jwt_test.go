package jwt

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJWTManagerLifecycle(t *testing.T) {
	mgr := NewManager("super-secret-test-key", "go-template", time.Minute, time.Hour)

	pair, err := mgr.GenerateTokenPair("user-123", "alice@example.com", "admin")
	require.NoError(t, err)
	assert.NotEmpty(t, pair.AccessToken)
	assert.NotEmpty(t, pair.RefreshToken)
	assert.Equal(t, "Bearer", pair.TokenType)

	claims, err := mgr.Verify(pair.AccessToken, TokenTypeAccess)
	require.NoError(t, err)
	assert.Equal(t, "user-123", claims.UserID)
	assert.Equal(t, "alice@example.com", claims.Email)
	assert.Equal(t, "admin", claims.Role)

	// Refresh token should not pass access token verification.
	_, err = mgr.Verify(pair.RefreshToken, TokenTypeAccess)
	assert.Error(t, err)

	// Refresh token should pass refresh token verification.
	refClaims, err := mgr.Verify(pair.RefreshToken, TokenTypeRefresh)
	require.NoError(t, err)
	assert.Equal(t, "user-123", refClaims.UserID)

	// Expired token must fail.
	expiredMgr := NewManager("super-secret-test-key", "go-template", -time.Minute, -time.Minute)
	expiredPair, err := expiredMgr.GenerateTokenPair("u1", "a@b.com", "user")
	require.NoError(t, err)
	_, err = mgr.Verify(expiredPair.AccessToken, TokenTypeAccess)
	assert.Error(t, err)
}
