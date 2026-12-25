package test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"linked-clone/internal/infrastructure/database/migrations"
	testConfig "linked-clone/test/config"
	testDB "linked-clone/test/database"
	"linked-clone/test/helpers"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// RepositoryTestSuite covers behaviour that lives in SQL: queries, constraints
// and migrations.
type RepositoryTestSuite struct {
	BaseTestSuite
}

func TestRepositoryTestSuite(t *testing.T) {
	suite.Run(t, new(RepositoryTestSuite))
}

func (suite *RepositoryTestSuite) user(name string) *helpers.TestUser {
	return suite.AuthHelper.RegisterUser(name+"@example.com", name, "Test "+name, "password123")
}

// call sends a request, checks the status and decodes the data field into out.
func (suite *RepositoryTestSuite) call(want int, method, path string, as *helpers.TestUser, body, out interface{}) {
	suite.T().Helper()
	w := suite.AuthHelper.MakeAuthenticatedRequest(method, "/api/v1"+path, as.Token, body)
	suite.Require().Equal(want, w.Code, "%s %s: %s", method, path, w.Body.String())
	if out != nil {
		var envelope struct{ Data json.RawMessage }
		suite.Require().NoError(json.Unmarshal(w.Body.Bytes(), &envelope))
		suite.Require().NoError(json.Unmarshal(envelope.Data, out))
	}
}

func (suite *RepositoryTestSuite) connect(from, to *helpers.TestUser) uint {
	var connection struct{ ID uint }
	suite.call(http.StatusOK, "POST", "/users/connections/request", from, map[string]uint{"user_id": to.ID}, &connection)
	suite.call(http.StatusOK, "POST", fmt.Sprintf("/users/connections/%d/accept", connection.ID), to, nil, nil)
	return connection.ID
}

func (suite *RepositoryTestSuite) TestJobSearch() {
	recruiter := suite.user("recruiter")
	for title, location := range map[string]string{"Golang Engineer": "Jakarta", "Data Analyst": "Singapore"} {
		suite.call(http.StatusOK, "POST", "/jobs", recruiter, map[string]string{
			"title": title, "company": "ACME", "location": location, "job_type": "full_time",
			"experience_level": "mid",
			"description":      "A job description that is long enough to pass the validation rules.",
		}, nil)
	}

	for path, want := range map[string][]string{
		"/jobs/search?q=golang":                    {"Golang Engineer"},
		"/jobs/search?q=acme&location=singapore":   {"Data Analyst"},
		"/jobs/search?q=nothing":                   nil,
		"/jobs?location=jakarta":                   {"Golang Engineer"},
		"/jobs?location=jakarta&job_type=contract": nil,
	} {
		var result struct{ Jobs []struct{ Title string } }
		suite.call(http.StatusOK, "GET", path, recruiter, nil, &result)
		var titles []string
		for _, job := range result.Jobs {
			titles = append(titles, job.Title)
		}
		suite.Equal(want, titles, path)
	}
}

func (suite *RepositoryTestSuite) TestAPostCanBeLikedAgain() {
	alice := suite.user("alice")
	suite.Require().NoError(suite.TestDB.DB.Exec("INSERT INTO posts (user_id, content) VALUES (?, 'hello')", alice.ID).Error)

	suite.call(http.StatusOK, "POST", "/posts/1/like", alice, nil, nil)
	suite.call(http.StatusOK, "DELETE", "/posts/1/like", alice, nil, nil)
	suite.call(http.StatusOK, "POST", "/posts/1/like", alice, nil, nil)
	suite.call(http.StatusConflict, "POST", "/posts/1/like", alice, nil, nil)
}

func (suite *RepositoryTestSuite) TestUsersCanReconnectAfterRemoval() {
	alice, bob := suite.user("alice"), suite.user("bob")

	id := suite.connect(alice, bob)
	suite.call(http.StatusOK, "DELETE", fmt.Sprintf("/users/connections/%d", id), bob, nil, nil)
	suite.connect(alice, bob)
}

func (suite *RepositoryTestSuite) TestBlockIsStoredWithTheBlockerAsRequester() {
	alice, bob := suite.user("alice"), suite.user("bob")
	suite.connect(bob, alice)

	suite.call(http.StatusOK, "POST", fmt.Sprintf("/users/connections/block/%d", bob.ID), alice, nil, nil)
	suite.call(http.StatusForbidden, "DELETE", fmt.Sprintf("/users/connections/block/%d", alice.ID), bob, nil, nil)

	var status struct {
		RequesterID uint `json:"requester_id"`
		Status      string
	}
	suite.call(http.StatusOK, "GET", fmt.Sprintf("/users/connections/status/%d", bob.ID), alice, nil, &status)
	suite.Equal(alice.ID, status.RequesterID)
	suite.Equal("blocked", status.Status)
}

func (suite *RepositoryTestSuite) TestMutualConnections() {
	alice, bob := suite.user("alice"), suite.user("bob")
	carol, dave, erin := suite.user("carol"), suite.user("dave"), suite.user("erin")

	suite.connect(alice, bob)
	suite.connect(alice, carol)
	suite.connect(carol, bob)
	suite.connect(alice, dave)
	suite.connect(bob, erin)
	suite.connect(dave, erin) // links a friend of each, but is not mutual
	former := suite.connect(dave, bob)
	suite.call(http.StatusOK, "DELETE", fmt.Sprintf("/users/connections/%d", former), bob, nil, nil)

	var result struct {
		Mutual []struct {
			RequesterID uint `json:"requester_id"`
			AddresseeID uint `json:"addressee_id"`
		} `json:"mutual_connections"`
	}
	suite.call(http.StatusOK, "GET", fmt.Sprintf("/users/connections/mutual/%d", bob.ID), alice, nil, &result)

	suite.Require().Len(result.Mutual, 1, "only carol is connected to both")
	suite.Equal(alice.ID, result.Mutual[0].RequesterID)
	suite.Equal(carol.ID, result.Mutual[0].AddresseeID)
}

func (suite *RepositoryTestSuite) TestSessionLifecycle() {
	alice := suite.user("alice")
	refresh := func(want int) {
		suite.call(want, "POST", "/auth/refresh", alice, map[string]string{"refresh_token": alice.RefreshToken}, nil)
	}

	refresh(http.StatusOK)
	suite.call(http.StatusOK, "DELETE", "/auth/sessions", alice, nil, nil)
	refresh(http.StatusUnauthorized)
}

// This runs outside the suite because dropping tables and types invalidates
// the statements that pooled connections have already prepared.
func TestMigrationsCanBeRolledBackAndReapplied(t *testing.T) {
	cfg, ok, err := testConfig.LoadTestConfig()
	require.NoError(t, err)
	if !ok {
		t.Skip("integration tests need PostgreSQL: set TEST_DB_NAME (see README)")
	}
	testDB, err := testDB.NewTestDB(cfg)
	require.NoError(t, err)
	defer testDB.Close()

	db, err := testDB.DB.DB()
	require.NoError(t, err)
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	require.NoError(t, err)

	_, err = provider.DownTo(context.Background(), 0)
	require.NoError(t, err)
	_, err = provider.Up(context.Background())
	require.NoError(t, err)
}
