package worker

import (
	"context"
	"time"

	"github.com/kaungmyathan22/golang-chat-service/internal/config"
	"github.com/kaungmyathan22/golang-chat-service/internal/queue"
	"github.com/kaungmyathan22/golang-chat-service/internal/service"

	"go.uber.org/zap"
)

// Pool polls the queue and hands work to the service.
type Pool struct {
	cfg   config.WorkerConfig
	queue *queue.Client
	svc   *service.UserService
	log   *zap.Logger
}

func NewPool(cfg config.WorkerConfig, q *queue.Client, svc *service.UserService, log *zap.Logger) *Pool {
	return &Pool{cfg: cfg, queue: q, svc: svc, log: log}
}

func (p *Pool) Start(ctx context.Context) {
	for i := 0; i < p.cfg.NumWorkers; i++ {
		i := i
		go p.loop(ctx, i)
	}
}

func (p *Pool) loop(ctx context.Context, id int) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		msg, err := p.queue.Dequeue(ctx, p.cfg.QueueName, 2*time.Second)
		if err != nil {
			continue
		}
		p.log.Info("worker task", zap.Int("worker", id), zap.String("payload", msg))
		_ = p.svc.HandleQueuePayload(ctx, msg)
	}
}
