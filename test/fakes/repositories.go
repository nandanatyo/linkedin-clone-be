// Package fakes holds in-memory implementations of the repository and service
// interfaces, so that the API can be tested without external services.
package fakes

import (
	"context"
	"linked-clone/internal/domain/entities"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// Store is the shared in-memory state behind the fake repositories.
type Store struct {
	mu           sync.Mutex
	nextID       uint
	Users        map[uint]*entities.User
	Sessions     map[uint]*entities.Session
	Posts        map[uint]*entities.Post
	Likes        map[uint]*entities.Like
	Comments     map[uint]*entities.Comment
	Jobs         map[uint]*entities.Job
	Applications map[uint]*entities.Application
	Connections  map[uint]*entities.Connection

	// LastLimit records the limit of the most recent list query.
	LastLimit int
}

func NewStore() *Store {
	return &Store{
		Users:        map[uint]*entities.User{},
		Sessions:     map[uint]*entities.Session{},
		Posts:        map[uint]*entities.Post{},
		Likes:        map[uint]*entities.Like{},
		Comments:     map[uint]*entities.Comment{},
		Jobs:         map[uint]*entities.Job{},
		Applications: map[uint]*entities.Application{},
		Connections:  map[uint]*entities.Connection{},
	}
}

func (s *Store) id() uint {
	s.nextID++
	return s.nextID
}

func insert[T any](s *Store, table map[uint]*T, row *T, id *uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	*id = s.id()
	stored := *row
	table[*id] = &stored
	return nil
}

func get[T any](s *Store, table map[uint]*T, id uint) (*T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := table[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	found := *row
	return &found, nil
}

func save[T any](s *Store, table map[uint]*T, row *T, id uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored := *row
	table[id] = &stored
	return nil
}

func remove[T any](s *Store, table map[uint]*T, id uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(table, id)
	return nil
}

func list[T any](s *Store, table map[uint]*T, limit, offset int, match func(*T) bool) []*T {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LastLimit = limit

	ids := make([]int, 0, len(table))
	for id := range table {
		ids = append(ids, int(id))
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ids)))

	var rows []*T
	for _, id := range ids {
		if row := table[uint(id)]; match(row) {
			found := *row
			rows = append(rows, &found)
		}
	}
	if offset >= len(rows) {
		return nil
	}
	rows = rows[offset:]
	if limit >= 0 && limit < len(rows) {
		rows = rows[:limit]
	}
	return rows
}

func first[T any](s *Store, table map[uint]*T, match func(*T) bool) (*T, error) {
	rows := list(s, table, 1, 0, match)
	if len(rows) == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return rows[0], nil
}

type UserRepository struct{ *Store }

func (r UserRepository) Create(_ context.Context, u *entities.User) error {
	return insert(r.Store, r.Users, u, &u.ID)
}

func (r UserRepository) GetByID(_ context.Context, id uint) (*entities.User, error) {
	return get(r.Store, r.Users, id)
}

func (r UserRepository) GetByEmail(_ context.Context, email string) (*entities.User, error) {
	return first(r.Store, r.Users, func(u *entities.User) bool { return u.Email == email })
}

func (r UserRepository) GetByUsername(_ context.Context, username string) (*entities.User, error) {
	return first(r.Store, r.Users, func(u *entities.User) bool { return u.Username == username })
}

func (r UserRepository) Update(_ context.Context, u *entities.User) error {
	return save(r.Store, r.Users, u, u.ID)
}

func (r UserRepository) Delete(_ context.Context, id uint) error {
	return remove(r.Store, r.Users, id)
}

func (r UserRepository) Search(_ context.Context, query string, limit, offset int) ([]*entities.User, error) {
	return list(r.Store, r.Users, limit, offset, func(u *entities.User) bool {
		return strings.Contains(u.Username, query) || strings.Contains(u.FullName, query)
	}), nil
}

func (r UserRepository) VerifyEmail(ctx context.Context, id uint) error {
	u, err := r.GetByID(ctx, id)
	if err != nil {
		return err
	}
	u.IsVerified = true
	return r.Update(ctx, u)
}

func (r UserRepository) UpdatePremiumStatus(ctx context.Context, id uint, premium bool, until *time.Time) error {
	u, err := r.GetByID(ctx, id)
	if err != nil {
		return err
	}
	u.IsPremium, u.PremiumUntil = premium, until
	return r.Update(ctx, u)
}

type SessionRepository struct{ *Store }

func (r SessionRepository) Create(_ context.Context, s *entities.Session) error {
	return insert(r.Store, r.Sessions, s, &s.ID)
}

func (r SessionRepository) usable(s *entities.Session) bool {
	return s.Status == entities.SessionActive && s.ExpiresAt.After(time.Now())
}

func (r SessionRepository) GetByRefreshToken(ctx context.Context, token string) (*entities.Session, error) {
	s, err := first(r.Store, r.Sessions, func(s *entities.Session) bool {
		return s.RefreshToken == token && r.usable(s)
	})
	if err != nil {
		return nil, err
	}
	if u, err := (UserRepository{r.Store}).GetByID(ctx, s.UserID); err == nil {
		s.User = *u
	}
	return s, nil
}

func (r SessionRepository) GetByTokenHash(_ context.Context, hash string) (*entities.Session, error) {
	return first(r.Store, r.Sessions, func(s *entities.Session) bool {
		return s.TokenHash == hash && r.usable(s)
	})
}

func (r SessionRepository) GetUserActiveSessions(_ context.Context, userID uint, limit, offset int) ([]*entities.Session, error) {
	return list(r.Store, r.Sessions, limit, offset, func(s *entities.Session) bool {
		return s.UserID == userID && r.usable(s)
	}), nil
}

func (r SessionRepository) Update(_ context.Context, s *entities.Session) error {
	return save(r.Store, r.Sessions, s, s.ID)
}

func (r SessionRepository) UpdateLastUsedAt(_ context.Context, id uint, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.Sessions[id]; ok {
		s.LastUsedAt = &at
	}
	return nil
}

func (r SessionRepository) revoke(match func(*entities.Session) bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.Sessions {
		if match(s) {
			s.Status = entities.SessionRevoked
		}
	}
	return nil
}

func (r SessionRepository) RevokeSession(_ context.Context, id uint) error {
	return r.revoke(func(s *entities.Session) bool { return s.ID == id })
}

func (r SessionRepository) RevokeUserSessions(_ context.Context, userID uint) error {
	return r.revoke(func(s *entities.Session) bool { return s.UserID == userID })
}

func (r SessionRepository) RevokeSessionByToken(_ context.Context, token string) error {
	return r.revoke(func(s *entities.Session) bool { return s.RefreshToken == token })
}

func (r SessionRepository) DeleteExpiredSessions(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, s := range r.Sessions {
		if s.ExpiresAt.Before(time.Now()) {
			delete(r.Sessions, id)
		}
	}
	return nil
}

func (r SessionRepository) Delete(_ context.Context, id uint) error {
	return remove(r.Store, r.Sessions, id)
}

type PostRepository struct{ *Store }

func (r PostRepository) Create(_ context.Context, p *entities.Post) error {
	return insert(r.Store, r.Posts, p, &p.ID)
}

func (r PostRepository) GetByID(_ context.Context, id uint) (*entities.Post, error) {
	return get(r.Store, r.Posts, id)
}

func (r PostRepository) GetByUserID(_ context.Context, userID uint, limit, offset int) ([]*entities.Post, error) {
	return list(r.Store, r.Posts, limit, offset, func(p *entities.Post) bool { return p.UserID == userID }), nil
}

func (r PostRepository) GetFeed(ctx context.Context, userID uint, limit, offset int) ([]*entities.Post, error) {
	return r.GetByUserID(ctx, userID, limit, offset)
}

func (r PostRepository) Update(_ context.Context, p *entities.Post) error {
	return save(r.Store, r.Posts, p, p.ID)
}

func (r PostRepository) Delete(_ context.Context, id uint) error {
	return remove(r.Store, r.Posts, id)
}

func (r PostRepository) addLikes(id uint, delta int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, ok := r.Posts[id]; ok {
		p.LikeCount += delta
	}
	return nil
}

func (r PostRepository) IncrementLikeCount(_ context.Context, id uint) error {
	return r.addLikes(id, 1)
}

func (r PostRepository) DecrementLikeCount(_ context.Context, id uint) error {
	return r.addLikes(id, -1)
}

type LikeRepository struct{ *Store }

func (r LikeRepository) Create(_ context.Context, l *entities.Like) error {
	return insert(r.Store, r.Likes, l, &l.ID)
}

func (r LikeRepository) Delete(ctx context.Context, userID, postID uint) error {
	l, err := r.FindByUserAndPost(ctx, userID, postID)
	if err != nil {
		return err
	}
	return remove(r.Store, r.Likes, l.ID)
}

func (r LikeRepository) FindByUserAndPost(_ context.Context, userID, postID uint) (*entities.Like, error) {
	return first(r.Store, r.Likes, func(l *entities.Like) bool { return l.UserID == userID && l.PostID == postID })
}

func (r LikeRepository) GetPostLikes(_ context.Context, postID uint, limit, offset int) ([]*entities.Like, error) {
	return list(r.Store, r.Likes, limit, offset, func(l *entities.Like) bool { return l.PostID == postID }), nil
}

type CommentRepository struct{ *Store }

func (r CommentRepository) Create(_ context.Context, c *entities.Comment) error {
	return insert(r.Store, r.Comments, c, &c.ID)
}

func (r CommentRepository) GetByID(_ context.Context, id uint) (*entities.Comment, error) {
	return get(r.Store, r.Comments, id)
}

func (r CommentRepository) GetByPostID(_ context.Context, postID uint, limit, offset int) ([]*entities.Comment, error) {
	return list(r.Store, r.Comments, limit, offset, func(c *entities.Comment) bool { return c.PostID == postID }), nil
}

func (r CommentRepository) Update(_ context.Context, c *entities.Comment) error {
	return save(r.Store, r.Comments, c, c.ID)
}

func (r CommentRepository) Delete(_ context.Context, id uint) error {
	return remove(r.Store, r.Comments, id)
}

type JobRepository struct{ *Store }

func (r JobRepository) Create(_ context.Context, j *entities.Job) error {
	return insert(r.Store, r.Jobs, j, &j.ID)
}

func (r JobRepository) GetByID(_ context.Context, id uint) (*entities.Job, error) {
	return get(r.Store, r.Jobs, id)
}

func (r JobRepository) GetByUserID(_ context.Context, userID uint, limit, offset int) ([]*entities.Job, error) {
	return list(r.Store, r.Jobs, limit, offset, func(j *entities.Job) bool { return j.UserID == userID }), nil
}

func (r JobRepository) GetAll(_ context.Context, _ map[string]interface{}, limit, offset int) ([]*entities.Job, error) {
	return list(r.Store, r.Jobs, limit, offset, func(j *entities.Job) bool { return j.IsActive }), nil
}

func (r JobRepository) Update(_ context.Context, j *entities.Job) error {
	return save(r.Store, r.Jobs, j, j.ID)
}

func (r JobRepository) Delete(_ context.Context, id uint) error {
	return remove(r.Store, r.Jobs, id)
}

func (r JobRepository) IncrementApplicationCount(_ context.Context, id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j, ok := r.Jobs[id]; ok {
		j.ApplicationCount++
	}
	return nil
}

func (r JobRepository) Search(_ context.Context, query string, _ map[string]interface{}, limit, offset int) ([]*entities.Job, error) {
	return list(r.Store, r.Jobs, limit, offset, func(j *entities.Job) bool {
		return j.IsActive && strings.Contains(j.Title, query)
	}), nil
}

type ApplicationRepository struct{ *Store }

func (r ApplicationRepository) Create(_ context.Context, a *entities.Application) error {
	return insert(r.Store, r.Applications, a, &a.ID)
}

func (r ApplicationRepository) GetByID(_ context.Context, id uint) (*entities.Application, error) {
	return get(r.Store, r.Applications, id)
}

func (r ApplicationRepository) GetByUserID(_ context.Context, userID uint, limit, offset int) ([]*entities.Application, error) {
	return list(r.Store, r.Applications, limit, offset, func(a *entities.Application) bool { return a.UserID == userID }), nil
}

func (r ApplicationRepository) GetByJobID(_ context.Context, jobID uint, limit, offset int) ([]*entities.Application, error) {
	return list(r.Store, r.Applications, limit, offset, func(a *entities.Application) bool { return a.JobID == jobID }), nil
}

func (r ApplicationRepository) Update(_ context.Context, a *entities.Application) error {
	return save(r.Store, r.Applications, a, a.ID)
}

func (r ApplicationRepository) Delete(_ context.Context, id uint) error {
	return remove(r.Store, r.Applications, id)
}

func (r ApplicationRepository) FindByUserAndJob(_ context.Context, userID, jobID uint) (*entities.Application, error) {
	return first(r.Store, r.Applications, func(a *entities.Application) bool { return a.UserID == userID && a.JobID == jobID })
}

type ConnectionRepository struct{ *Store }

func involves(c *entities.Connection, userID uint) bool {
	return c.RequesterID == userID || c.AddresseeID == userID
}

func (r ConnectionRepository) Create(_ context.Context, c *entities.Connection) error {
	return insert(r.Store, r.Connections, c, &c.ID)
}

func (r ConnectionRepository) GetByID(_ context.Context, id uint) (*entities.Connection, error) {
	return get(r.Store, r.Connections, id)
}

func (r ConnectionRepository) FindConnection(_ context.Context, a, b uint) (*entities.Connection, error) {
	return first(r.Store, r.Connections, func(c *entities.Connection) bool { return involves(c, a) && involves(c, b) })
}

func (r ConnectionRepository) GetUserConnections(_ context.Context, userID uint, status entities.ConnectionStatus, limit, offset int) ([]*entities.Connection, error) {
	return list(r.Store, r.Connections, limit, offset, func(c *entities.Connection) bool {
		return involves(c, userID) && c.Status == status
	}), nil
}

func (r ConnectionRepository) GetConnectionRequests(_ context.Context, userID uint, limit, offset int) ([]*entities.Connection, error) {
	return list(r.Store, r.Connections, limit, offset, func(c *entities.Connection) bool {
		return c.AddresseeID == userID && c.Status == entities.ConnectionPending
	}), nil
}

func (r ConnectionRepository) GetSentRequests(_ context.Context, userID uint, limit, offset int) ([]*entities.Connection, error) {
	return list(r.Store, r.Connections, limit, offset, func(c *entities.Connection) bool {
		return c.RequesterID == userID && c.Status == entities.ConnectionPending
	}), nil
}

func (r ConnectionRepository) Update(_ context.Context, c *entities.Connection) error {
	return save(r.Store, r.Connections, c, c.ID)
}

func (r ConnectionRepository) Delete(_ context.Context, id uint) error {
	return remove(r.Store, r.Connections, id)
}

// GetMutualConnections is query logic, so only the integration tests cover it.
func (r ConnectionRepository) GetMutualConnections(context.Context, uint, uint, int, int) ([]*entities.Connection, error) {
	return nil, nil
}
