package test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authHandler "linked-clone/internal/api/auth/handler"
	authService "linked-clone/internal/api/auth/service"
	jobHandler "linked-clone/internal/api/job/handler"
	jobService "linked-clone/internal/api/job/service"
	postHandler "linked-clone/internal/api/post/handler"
	postService "linked-clone/internal/api/post/service"
	userHandler "linked-clone/internal/api/user/handler"
	userService "linked-clone/internal/api/user/service"
	"linked-clone/internal/config"
	"linked-clone/internal/config/server/routes"
	"linked-clone/internal/domain/entities"
	"linked-clone/pkg/auth"
	"linked-clone/pkg/logger"
	validation "linked-clone/pkg/validator"
	"linked-clone/test/fakes"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testAPI is the real router, middleware, handlers and services on top of
// in-memory repositories. It needs no database, Redis or S3.
type testAPI struct {
	t       *testing.T
	router  *gin.Engine
	store   *fakes.Store
	redis   *fakes.Redis
	storage *fakes.Storage
}

type account struct {
	ID           uint
	Email        string
	AccessToken  string
	RefreshToken string
}

func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	t.Setenv("APP_ENV", "test")

	store := fakes.NewStore()
	redis := fakes.NewRedis()
	storage := &fakes.Storage{}
	log := logger.NewStructuredLogger()
	validator := validation.NewValidator()

	users := fakes.UserRepository{Store: store}
	connections := fakes.ConnectionRepository{Store: store}
	jwtService := auth.NewJWTService("test-secret", 1, fakes.SessionRepository{Store: store})

	authSvc := authService.NewAuthService(users, jwtService, fakes.Email{}, redis, log)
	userSvc := userService.NewUserService(users, storage, log)
	connectionSvc := userService.NewConnectionService(connections, users, storage, log)
	postSvc := postService.NewPostService(fakes.PostRepository{Store: store}, users,
		fakes.LikeRepository{Store: store}, fakes.CommentRepository{Store: store}, storage, log)
	jobSvc := jobService.NewJobService(fakes.JobRepository{Store: store},
		fakes.ApplicationRepository{Store: store}, users, storage, log)

	router := config.NewGinEngine(&config.Config{Server: config.ServerConfig{Environment: "test"}}, log)
	routes.SetupRoutes(router, &routes.Dependencies{
		JWTService:        jwtService,
		Logger:            log,
		UserRepository:    users,
		AuthHandler:       authHandler.NewAuthHandler(authSvc, validator, log),
		UserHandler:       userHandler.NewUserHandler(userSvc, validator, log),
		ConnectionHandler: userHandler.NewConnectionHandler(connectionSvc, validator, log),
		PostHandler:       postHandler.NewPostHandler(postSvc, validator, log),
		JobHandler:        jobHandler.NewJobHandler(jobSvc, validator, log),
	})

	return &testAPI{t: t, router: router, store: store, redis: redis, storage: storage}
}

func (a *testAPI) do(req *http.Request, token string) *httptest.ResponseRecorder {
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, req)
	return w
}

func (a *testAPI) call(method, path, token string, body interface{}) *httptest.ResponseRecorder {
	a.t.Helper()
	payload := &bytes.Buffer{}
	if body != nil {
		require.NoError(a.t, json.NewEncoder(payload).Encode(body))
	}
	req := httptest.NewRequest(method, "/api/v1"+path, payload)
	req.Header.Set("Content-Type", "application/json")
	return a.do(req, token)
}

func (a *testAPI) register(username string) account {
	a.t.Helper()
	w := a.call("POST", "/auth/register", "", gin.H{
		"email": username + "@example.com", "username": username,
		"full_name": "Test " + username, "password": "password123",
	})
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())

	var res struct {
		Data struct {
			User         struct{ ID uint }
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
		}
	}
	require.NoError(a.t, json.Unmarshal(w.Body.Bytes(), &res))
	return account{
		ID: res.Data.User.ID, Email: username + "@example.com",
		AccessToken: res.Data.AccessToken, RefreshToken: res.Data.RefreshToken,
	}
}

func (a *testAPI) addPost(owner account) string {
	post := &entities.Post{UserID: owner.ID, Content: "hello"}
	require.NoError(a.t, fakes.PostRepository{Store: a.store}.Create(context.Background(), post))
	return fmt.Sprintf("/posts/%d", post.ID)
}

func (a *testAPI) addJob(owner account) string {
	job := &entities.Job{UserID: owner.ID, Title: "Go engineer", IsActive: true}
	require.NoError(a.t, fakes.JobRepository{Store: a.store}.Create(context.Background(), job))
	return fmt.Sprintf("/jobs/%d", job.ID)
}

func (a *testAPI) connect(from, to account) string {
	a.t.Helper()
	w := a.call("POST", "/users/connections/request", from.AccessToken, gin.H{"user_id": to.ID})
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	var res struct{ Data struct{ ID uint } }
	require.NoError(a.t, json.Unmarshal(w.Body.Bytes(), &res))
	return fmt.Sprintf("/users/connections/%d", res.Data.ID)
}

func multipartRequest(t *testing.T, path, field, filename string, size int) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile(field, filename)
	require.NoError(t, err)
	_, err = part.Write(bytes.Repeat([]byte("a"), size))
	require.NoError(t, err)
	require.NoError(t, form.Close())
	req := httptest.NewRequest("POST", "/api/v1"+path, body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	return req
}

func TestProtectedRoutesRequireAToken(t *testing.T) {
	api := newTestAPI(t)

	for _, route := range []string{
		"GET /users/profile", "PUT /users/profile", "POST /users/profile/picture",
		"GET /users/connections", "POST /users/connections/request", "POST /users/connections/block/1",
		"GET /posts", "POST /posts", "PUT /posts/1", "DELETE /posts/1", "POST /posts/1/like",
		"POST /posts/1/comments", "PUT /posts/comments/1", "DELETE /posts/comments/1",
		"POST /jobs", "PUT /jobs/1", "DELETE /jobs/1", "POST /jobs/1/apply",
		"GET /jobs/1/applications", "GET /jobs/my/jobs", "GET /jobs/my/applications",
		"GET /auth/sessions", "DELETE /auth/sessions", "DELETE /auth/sessions/1", "POST /auth/logout",
	} {
		method, path, _ := strings.Cut(route, " ")
		assert.Equal(t, http.StatusUnauthorized, api.call(method, path, "", nil).Code, route)
		assert.Equal(t, http.StatusUnauthorized, api.call(method, path, "not-a-jwt", nil).Code, route)
	}
}

func TestOnlyTheOwnerCanChangeAResource(t *testing.T) {
	api := newTestAPI(t)
	owner, other := api.register("owner"), api.register("other")
	post, job := api.addPost(owner), api.addJob(owner)

	w := api.call("POST", post+"/comments", owner.AccessToken, gin.H{"content": "mine"})
	require.Equal(t, http.StatusOK, w.Code)
	var res struct{ Data struct{ ID uint } }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	comment := fmt.Sprintf("/posts/comments/%d", res.Data.ID)

	// The owner's turn runs last because it deletes the resources.
	for _, step := range []struct {
		who    account
		status int
	}{{other, http.StatusForbidden}, {owner, http.StatusOK}} {
		token := step.who.AccessToken
		assert.Equal(t, step.status, api.call("PUT", post, token, gin.H{"content": "edited"}).Code, "update post")
		assert.Equal(t, step.status, api.call("PUT", comment, token, gin.H{"content": "edited"}).Code, "update comment")
		assert.Equal(t, step.status, api.call("DELETE", comment, token, nil).Code, "delete comment")
		assert.Equal(t, step.status, api.call("DELETE", post, token, nil).Code, "delete post")
		assert.Equal(t, step.status, api.call("PUT", job, token, gin.H{"company": "ACME"}).Code, "update job")
		assert.Equal(t, step.status, api.call("GET", job+"/applications", token, nil).Code, "list applications")
		assert.Equal(t, step.status, api.call("DELETE", job, token, nil).Code, "delete job")
	}
}

func TestMissingResourcesReturnNotFound(t *testing.T) {
	api := newTestAPI(t)
	token := api.register("alice").AccessToken

	for _, tc := range []struct {
		route string
		body  interface{}
	}{
		{"GET /users/999", nil},
		{"GET /posts/999", nil},
		{"PUT /posts/999", gin.H{"content": "x"}},
		{"DELETE /posts/999", nil},
		{"POST /posts/999/like", nil},
		{"DELETE /posts/999/like", nil},
		{"GET /posts/999/likes", nil},
		{"GET /posts/999/comments", nil},
		{"GET /jobs/999", nil},
		{"PUT /jobs/999", gin.H{"company": "ACME"}},
		{"DELETE /jobs/999", nil},
		{"POST /jobs/999/apply", gin.H{}},
		{"GET /jobs/999/applications", nil},
		{"POST /users/connections/request", gin.H{"user_id": 999}},
		{"POST /users/connections/999/accept", nil},
		{"POST /users/connections/999/reject", nil},
		{"DELETE /users/connections/999", nil},
		{"POST /users/connections/block/999", nil},
		{"DELETE /auth/sessions/999", nil},
	} {
		method, path, _ := strings.Cut(tc.route, " ")
		w := api.call(method, path, token, tc.body)
		assert.Equal(t, http.StatusNotFound, w.Code, "%s: %s", tc.route, w.Body.String())
	}
}

func TestLikes(t *testing.T) {
	api := newTestAPI(t)
	alice := api.register("alice")
	post := api.addPost(alice)

	assert.Equal(t, http.StatusOK, api.call("POST", post+"/like", alice.AccessToken, nil).Code)
	assert.Equal(t, http.StatusConflict, api.call("POST", post+"/like", alice.AccessToken, nil).Code)
	assert.Contains(t, api.call("GET", post, "", nil).Body.String(), `"like_count":1`)

	assert.Equal(t, http.StatusOK, api.call("DELETE", post+"/like", alice.AccessToken, nil).Code)
	assert.Equal(t, http.StatusNotFound, api.call("DELETE", post+"/like", alice.AccessToken, nil).Code)
	assert.Contains(t, api.call("GET", post, "", nil).Body.String(), `"like_count":0`)
}

func TestApplyingTwiceIsAConflict(t *testing.T) {
	api := newTestAPI(t)
	owner, candidate := api.register("owner"), api.register("candidate")
	job := api.addJob(owner)

	assert.Equal(t, http.StatusOK, api.call("POST", job+"/apply", candidate.AccessToken, gin.H{}).Code)
	assert.Equal(t, http.StatusConflict, api.call("POST", job+"/apply", candidate.AccessToken, gin.H{}).Code)
	assert.Contains(t, api.call("GET", job, "", nil).Body.String(), `"application_count":1`)
}

func TestInvalidInputIsRejectedWithoutPanicking(t *testing.T) {
	api := newTestAPI(t)
	token := api.register("alice").AccessToken

	// These fields are not strings, which used to panic while the error was built.
	w := api.call("POST", "/users/connections/request", token, gin.H{"user_id": 0})
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "UserID is required")

	w = api.call("POST", "/jobs", token, gin.H{"title": "Go engineer", "job_type": "gig", "salary_min": -1})
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())

	w = api.call("POST", "/auth/register", "", gin.H{
		"email": "bob@example.com", "username": "bob", "full_name": "Bob", "password": "hunter2",
	})
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.NotContains(t, w.Body.String(), "hunter2", "passwords must not be echoed back")
}

func TestListLimitIsBounded(t *testing.T) {
	api := newTestAPI(t)

	for query, want := range map[string]int{
		"": 10, "&limit=25": 25, "&limit=-1": 10, "&limit=0": 10, "&limit=abc": 10, "&limit=100000": 100,
	} {
		w := api.call("GET", "/users/search?q=a"+query, "", nil)
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, want, api.store.LastLimit, "query %q", query)
	}
}

func TestSessions(t *testing.T) {
	api := newTestAPI(t)
	alice, mallory := api.register("alice"), api.register("mallory")
	refresh := func(token string) int {
		return api.call("POST", "/auth/refresh", "", gin.H{"refresh_token": token}).Code
	}
	sessionOf := func(user account) string {
		for id, session := range api.store.Sessions {
			if session.UserID == user.ID && session.Status == entities.SessionActive {
				return fmt.Sprintf("/auth/sessions/%d", id)
			}
		}
		require.Fail(t, "no active session")
		return ""
	}

	w := api.call("GET", "/auth/sessions", alice.AccessToken, nil)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), alice.RefreshToken, "session list must not expose refresh tokens")

	assert.Equal(t, http.StatusNotFound, api.call("DELETE", sessionOf(alice), mallory.AccessToken, nil).Code)
	assert.Equal(t, http.StatusOK, refresh(alice.RefreshToken), "another user must not revoke the session")

	assert.Equal(t, http.StatusOK, api.call("DELETE", sessionOf(alice), alice.AccessToken, nil).Code)
	assert.Equal(t, http.StatusUnauthorized, refresh(alice.RefreshToken))
	assert.Equal(t, http.StatusOK, refresh(mallory.RefreshToken))
}

func TestPasswordReset(t *testing.T) {
	api := newTestAPI(t)
	alice := api.register("alice")
	reset := func(email, code string) *httptest.ResponseRecorder {
		return api.call("POST", "/auth/reset-password", "", gin.H{
			"email": email, "code": code, "new_password": "new-password",
		})
	}

	require.Equal(t, http.StatusOK, api.call("POST", "/auth/forgot-password", "", gin.H{"email": alice.Email}).Code)
	code, err := api.redis.Get(context.Background(), fmt.Sprintf("password_reset:%d", alice.ID))
	require.NoError(t, err)

	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	assert.Equal(t, http.StatusBadRequest, reset(alice.Email, wrong).Code)
	assert.Equal(t, http.StatusBadRequest, reset("nobody@example.com", code).Code, "must not reveal unknown emails")
	assert.Equal(t, http.StatusOK, reset(alice.Email, code).Code)
	assert.Equal(t, http.StatusBadRequest, reset(alice.Email, code).Code, "a code works once")

	w := api.call("POST", "/auth/refresh", "", gin.H{"refresh_token": alice.RefreshToken})
	assert.Equal(t, http.StatusUnauthorized, w.Code, "old sessions must end with the old password")

	login := func(password string) int {
		return api.call("POST", "/auth/login", "", gin.H{"email": alice.Email, "password": password}).Code
	}
	assert.Equal(t, http.StatusUnauthorized, login("password123"))
	assert.Equal(t, http.StatusOK, login("new-password"))
}

func TestConnectionRequests(t *testing.T) {
	api := newTestAPI(t)
	alice, bob, eve := api.register("alice"), api.register("bob"), api.register("eve")
	connection := api.connect(alice, bob)

	request := gin.H{"user_id": alice.ID}
	assert.Equal(t, http.StatusConflict, api.call("POST", "/users/connections/request", bob.AccessToken, request).Code)

	assert.Equal(t, http.StatusForbidden, api.call("POST", connection+"/accept", alice.AccessToken, nil).Code)
	assert.Equal(t, http.StatusForbidden, api.call("POST", connection+"/reject", eve.AccessToken, nil).Code)
	assert.Equal(t, http.StatusForbidden, api.call("DELETE", connection, eve.AccessToken, nil).Code)

	assert.Equal(t, http.StatusOK, api.call("POST", connection+"/accept", bob.AccessToken, nil).Code)
	assert.Equal(t, http.StatusConflict, api.call("POST", connection+"/accept", bob.AccessToken, nil).Code)
	assert.Equal(t, http.StatusOK, api.call("DELETE", connection, alice.AccessToken, nil).Code)
}

func TestABlockCanOnlyBeLiftedByTheBlocker(t *testing.T) {
	for name, alreadyConnected := range map[string]bool{"strangers": false, "connected": true} {
		t.Run(name, func(t *testing.T) {
			api := newTestAPI(t)
			alice, mallory := api.register("alice"), api.register("mallory")
			if alreadyConnected {
				api.connect(mallory, alice)
			}
			blockAlice := fmt.Sprintf("/users/connections/block/%d", alice.ID)
			blockMallory := fmt.Sprintf("/users/connections/block/%d", mallory.ID)
			requestAlice := func() int {
				return api.call("POST", "/users/connections/request", mallory.AccessToken, gin.H{"user_id": alice.ID}).Code
			}

			require.Equal(t, http.StatusOK, api.call("POST", blockMallory, alice.AccessToken, nil).Code)
			assert.Equal(t, http.StatusForbidden, requestAlice())

			assert.Equal(t, http.StatusForbidden, api.call("DELETE", blockAlice, mallory.AccessToken, nil).Code, "unblock")
			for id := range api.store.Connections {
				path := fmt.Sprintf("/users/connections/%d", id)
				assert.Equal(t, http.StatusForbidden, api.call("DELETE", path, mallory.AccessToken, nil).Code, "remove")
			}
			assert.Equal(t, http.StatusConflict, api.call("POST", blockAlice, mallory.AccessToken, nil).Code, "take over")
			assert.Equal(t, http.StatusForbidden, requestAlice(), "the block must still stand")

			assert.Equal(t, http.StatusOK, api.call("DELETE", blockMallory, alice.AccessToken, nil).Code)
			assert.Equal(t, http.StatusOK, requestAlice())
		})
	}
}

func TestResumeUploadLimits(t *testing.T) {
	api := newTestAPI(t)
	owner, candidate := api.register("owner"), api.register("candidate")
	apply := api.addJob(owner) + "/apply"

	tooLarge := multipartRequest(t, apply, "resume", "cv.pdf", 5<<20+1)
	assert.Equal(t, http.StatusRequestEntityTooLarge, api.do(tooLarge, candidate.AccessToken).Code)

	wrongType := multipartRequest(t, apply, "resume", "cv.html", 10)
	assert.Equal(t, http.StatusBadRequest, api.do(wrongType, candidate.AccessToken).Code)

	disguised := multipartRequest(t, apply, "resume", "cv.html", 10)
	disguised.Header.Set("Content-Type", strings.Replace(disguised.Header.Get("Content-Type"), "multipart", "Multipart", 1))
	assert.Equal(t, http.StatusBadRequest, api.do(disguised, candidate.AccessToken).Code, "media types are case-insensitive")

	valid := multipartRequest(t, apply, "resume", "cv.pdf", 5<<20)
	assert.Equal(t, http.StatusOK, api.do(valid, candidate.AccessToken).Code)
}

func TestDeletingAPostDeletesItsImageAfterTheRequestEnds(t *testing.T) {
	api := newTestAPI(t)
	alice := api.register("alice")
	post := &entities.Post{UserID: alice.ID, Content: "hello", ImageURL: "posts/a.png"}
	require.NoError(t, fakes.PostRepository{Store: api.store}.Create(context.Background(), post))

	responded := make(chan struct{})
	result := make(chan error, 1)
	api.storage.OnDelete = func(ctx context.Context, _ string) error {
		<-responded
		result <- ctx.Err()
		return ctx.Err()
	}

	w := api.call("DELETE", fmt.Sprintf("/posts/%d", post.ID), alice.AccessToken, nil)
	require.Equal(t, http.StatusOK, w.Code)
	close(responded)

	select {
	case err := <-result:
		assert.NoError(t, err, "the delete must not use the finished request's context")
	case <-time.After(5 * time.Second):
		assert.Fail(t, "image was not deleted")
	}
}

func TestRateLimitIgnoresSpoofedForwardedFor(t *testing.T) {
	api := newTestAPI(t)
	var seen string
	api.router.GET("/ip", func(c *gin.Context) { seen = c.ClientIP() })

	req := httptest.NewRequest("GET", "/ip", nil)
	req.RemoteAddr = "203.0.113.7:4000"
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	api.do(req, "")

	assert.Equal(t, "203.0.113.7", seen)
}
