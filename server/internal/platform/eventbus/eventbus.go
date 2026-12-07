package eventbus

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/redis/go-redis/v9"
	"github.com/zhoujian/go-react-admin/server/internal/shared/events"
)

type Driver interface {
	events.Bus
	Driver() string
	Close() error
}

type MemoryBus struct {
	mu       sync.RWMutex
	handlers map[string][]events.Handler
}

func NewMemory() *MemoryBus {
	return &MemoryBus{handlers: make(map[string][]events.Handler)}
}

func (b *MemoryBus) Driver() string { return "memory" }
func (b *MemoryBus) Close() error   { return nil }

func (b *MemoryBus) Subscribe(topic string, handler events.Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[topic] = append(b.handlers[topic], handler)
}

func (b *MemoryBus) Publish(ctx context.Context, evt events.Event) error {
	b.mu.RLock()
	hs := append([]events.Handler(nil), b.handlers[evt.Topic]...)
	all := append([]events.Handler(nil), b.handlers["*"]...)
	b.mu.RUnlock()

	for _, h := range append(hs, all...) {
		if err := h(ctx, evt); err != nil {
			slog.WarnContext(ctx, "event handler failed", "topic", evt.Topic, "error", err)
		}
	}
	return nil
}

type RedisBus struct {
	client   *redis.Client
	channel  string
	mu       sync.RWMutex
	handlers map[string][]events.Handler
	cancel   context.CancelFunc
}

func NewRedis(ctx context.Context, client *redis.Client, channel string) *RedisBus {
	subCtx, cancel := context.WithCancel(ctx)
	b := &RedisBus{
		client:   client,
		channel:  channel,
		handlers: make(map[string][]events.Handler),
		cancel:   cancel,
	}
	pubsub := client.Subscribe(subCtx, channel)
	go func() {
		ch := pubsub.Channel()
		for {
			select {
			case <-subCtx.Done():
				_ = pubsub.Close()
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				var evt events.Event
				if err := json.Unmarshal([]byte(msg.Payload), &evt); err != nil {
					slog.Warn("redis eventbus decode failed", "error", err)
					continue
				}
				b.dispatch(subCtx, evt)
			}
		}
	}()
	return b
}

func (b *RedisBus) Driver() string { return "redis" }
func (b *RedisBus) Close() error {
	if b.cancel != nil {
		b.cancel()
	}
	return nil
}

func (b *RedisBus) Subscribe(topic string, handler events.Handler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers[topic] = append(b.handlers[topic], handler)
}

func (b *RedisBus) Publish(ctx context.Context, evt events.Event) error {
	raw, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	return b.client.Publish(ctx, b.channel, raw).Err()
}

func (b *RedisBus) dispatch(ctx context.Context, evt events.Event) {
	b.mu.RLock()
	hs := append([]events.Handler(nil), b.handlers[evt.Topic]...)
	all := append([]events.Handler(nil), b.handlers["*"]...)
	b.mu.RUnlock()
	for _, h := range append(hs, all...) {
		if err := h(ctx, evt); err != nil {
			slog.WarnContext(ctx, "redis event handler failed", "topic", evt.Topic, "error", err)
		}
	}
}
