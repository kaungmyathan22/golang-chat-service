package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/kaungmyathan22/golang-chat-service/internal/repository"
	"github.com/kaungmyathan22/golang-chat-service/internal/queue"
	"github.com/kaungmyathan22/golang-chat-service/internal/observability"

	"go.uber.org/zap"
)

type UserService struct {
	repo    *repository.UserRepository
	queue   *queue.Client
	log     *zap.Logger
	metrics *observability.Metrics
}

func NewUserService(
	repo *repository.UserRepository,
	q *queue.Client,
	log *zap.Logger,
	m *observability.Metrics,
) *UserService {
	return &UserService{
		repo:    repo,
		queue:   q,
		log:     log,
		metrics: m,
	}
}

func (s *UserService) CreateUser(ctx context.Context, email, name string) (*repository.User, error) {
	u, err := s.repo.Create(ctx, email, name)
	if err != nil {
		if errors.Is(err, repository.ErrDuplicateEmail) {
			return nil, repository.ErrDuplicateEmail
		}
		return nil, err
	}
	return u, nil
}

func (s *UserService) GetUser(ctx context.Context, id string) (*repository.User, error) {
	return s.repo.Get(ctx, id)
}

func (s *UserService) ListUsersPaged(ctx context.Context, page, limit int) ([]repository.User, int64, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	offset := (page - 1) * limit
	return s.repo.ListPaged(ctx, offset, limit)
}

func (s *UserService) EnqueueDemo(ctx context.Context, payload string) error {
	if s.queue == nil {
		return fmt.Errorf("queue not configured")
	}
	return s.queue.Enqueue(ctx, "tasks", payload)
}

// HandleQueuePayload processes a dequeued message (stub).
func (s *UserService) HandleQueuePayload(ctx context.Context, payload string) error {
	s.log.Info("queue payload", zap.String("payload", payload))
	return nil
}

func (s *UserService) PingDeps(ctx context.Context) error {
	_ = ctx
	return nil
}
