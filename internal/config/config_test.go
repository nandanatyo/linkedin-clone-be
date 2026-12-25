package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProductionRequiresARealJWTSecret(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production")

	for _, weak := range []string{"", "your-secret-key", "your-super-secret-jwt-key-here"} {
		t.Setenv("JWT_SECRET", weak)
		_, err := Load()
		assert.Error(t, err, "secret %q", weak)
	}

	t.Setenv("JWT_SECRET", strings.Repeat("x", 32))
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("x", 32), cfg.JWT.SecretKey)
}

func TestDevelopmentWorksWithoutAJWTSecret(t *testing.T) {
	t.Setenv("ENVIRONMENT", "development")
	t.Setenv("JWT_SECRET", "")
	_, err := Load()
	assert.NoError(t, err)
}
