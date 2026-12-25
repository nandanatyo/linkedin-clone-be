package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"linked-clone/internal/domain/entities"
	"linked-clone/pkg/logger"
	"linked-clone/test/fakes"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPremiumMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)

	for name, tc := range map[string]struct {
		user *entities.User
		want int
	}{
		"anonymous":        {nil, http.StatusUnauthorized},
		"free":             {&entities.User{}, http.StatusForbidden},
		"expired premium":  {&entities.User{IsPremium: true, PremiumUntil: &past}, http.StatusForbidden},
		"active premium":   {&entities.User{IsPremium: true, PremiumUntil: &future}, http.StatusOK},
		"lifetime premium": {&entities.User{IsPremium: true}, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			users := fakes.UserRepository{Store: fakes.NewStore()}
			router := gin.New()
			if tc.user != nil {
				require.NoError(t, users.Create(context.Background(), tc.user))
				router.Use(func(c *gin.Context) { c.Set(UserIDKey, tc.user.ID) })
			}
			router.GET("/", PremiumMiddleware(users, logger.NewLogger()), func(c *gin.Context) { c.Status(http.StatusOK) })

			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
			assert.Equal(t, tc.want, w.Code)
		})
	}
}
