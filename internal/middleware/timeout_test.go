package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"linked-clone/pkg/logger"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestTimeoutMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	log := logger.NewLogger()
	router := gin.New()
	router.Use(RecoveryMiddleware(log), TimeoutMiddleware(20*time.Millisecond, log))
	router.GET("/slow", func(c *gin.Context) { <-c.Request.Context().Done() })
	router.GET("/fast", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	router.GET("/panic", func(c *gin.Context) { panic("boom") })

	for path, want := range map[string]int{
		"/slow":  http.StatusRequestTimeout,
		"/fast":  http.StatusNoContent,
		"/panic": http.StatusInternalServerError,
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		assert.Equal(t, want, w.Code, path)
	}
}
