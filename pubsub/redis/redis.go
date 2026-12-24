// Package redis is a Redis-backed implementation of
// github.com/grx-gql/grx/pubsub.PubSub.
//
// It lives in a separate Go module so the root grx module remains
// dependency-free. Import it explicitly when you need cross-replica
// fan-out for GraphQL subscriptions:
//
//	import (
//	    redisps "github.com/grx-gql/grx/pubsub/redis"
//	    "github.com/redis/go-redis/v9"
//	)
//
//	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
//	bus, err := redisps.New(redisps.Config{Client: rdb, Prefix: "grx:"})
//
// The implementation uses standard Redis PUBLISH/SUBSCRIBE so it is
// fire-and-forget: published messages that have no live subscribers are
// dropped on the floor, matching Redis pub/sub semantics. Use Redis
// Streams (or another broker entirely) when delivery durability is
// required.
package redis

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/grx-gql/grx/pubsub"
	goredis "github.com/redis/go-redis/v9"
)

// Config configures the Redis-backed [PubSub].
type Config struct {
	// Client is the underlying go-redis client. Required. The caller
	// owns its lifecycle; PubSub.Close does not close the client so
	// the same connection pool can be reused for other Redis
	// operations (cache, queues, etc.).
	Client goredis.UniversalClient

	// Prefix is prepended to every topic before it is published or
	// subscribed. Use it to namespace channels alongside other
	// applications sharing the same Redis cluster (for example
	// "myapp:graphql:"). Optional.
	Prefix string

	// Buffer is the per-subscriber channel buffer. Slow consumers
	// whose buffer is full are dropped on Publish rather than blocking
	// the publisher. Defaults to 16 when zero or negative.
	Buffer int
}

const defaultBuffer = 16

// PubSub is a Redis-backed implementation of [pubsub.PubSub]. It uses a
// long-lived go-redis pubsub connection per subscription.
//
// PubSub is safe for concurrent use.
type PubSub struct {
	client goredis.UniversalClient
	prefix string
	buffer int

	mu     sync.Mutex
	closed atomic.Bool
	subs   map[*subscription]struct{}
}

type subscription struct {
	ps     *goredis.PubSub
	cancel context.CancelFunc
	ready  chan struct{}
}

// New constructs a [PubSub] from cfg. It returns an error when cfg is
// missing the required Client.
func New(cfg Config) (*PubSub, error) {
	if cfg.Client == nil {
		return nil, errors.New("redis pubsub: Config.Client is required")
	}
	if cfg.Buffer <= 0 {
		cfg.Buffer = defaultBuffer
	}
	return &PubSub{
		client: cfg.Client,
		prefix: cfg.Prefix,
		buffer: cfg.Buffer,
		subs:   make(map[*subscription]struct{}),
	}, nil
}

// Publish sends payload to the Redis channel for topic.
func (p *PubSub) Publish(ctx context.Context, topic string, payload []byte) error {
	if p.closed.Load() {
		return pubsub.ErrClosed
	}

	if err := p.client.Publish(ctx, p.channel(topic), payload).Err(); err != nil {
		return fmt.Errorf("redis pubsub: publish %q: %w", topic, err)
	}
	return nil
}

// Subscribe creates a Redis subscription on topic and forwards matching
// messages to the returned channel.
func (p *PubSub) Subscribe(ctx context.Context, topic string) (<-chan pubsub.Message, error) {
	if p.closed.Load() {
		return nil, pubsub.ErrClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("redis pubsub: subscribe %q: %w", topic, err)
	}

	// Track setup too. Close must be able to cancel a pending acknowledgement.
	subCtx, cancel := context.WithCancel(ctx)
	sub := &subscription{cancel: cancel}
	p.mu.Lock()
	if p.closed.Load() {
		p.mu.Unlock()
		cancel()
		return nil, pubsub.ErrClosed
	}
	p.subs[sub] = struct{}{}
	p.mu.Unlock()

	sub.ps = p.client.Subscribe(subCtx, p.channel(topic))
	sub.ready = make(chan struct{})
	out := make(chan pubsub.Message, p.buffer)
	go p.forward(subCtx, sub, topic, out)
	_, err := sub.ps.Receive(subCtx)
	if cause := subCtx.Err(); cause != nil {
		err = cause
	}
	if closed := p.closed.Load(); closed || err != nil {
		cancel()
		// Before ready, the worker can only close out. Wait for cleanup.
		<-out
		if closed {
			return nil, pubsub.ErrClosed
		}
		return nil, fmt.Errorf("redis pubsub: subscribe %q: %w", topic, err)
	}
	close(sub.ready)
	return out, nil
}

func (p *PubSub) forward(ctx context.Context, sub *subscription, topic string, out chan pubsub.Message) {
	defer close(out)
	defer p.remove(sub)
	defer sub.ps.Close()

	// During setup, closing the connection interrupts a blocked Receive.
	// Channel must not read from that connection until Receive has finished.
	done := ctx.Done()
	select {
	case <-done:
		return
	case <-sub.ready:
		if ctx.Err() != nil {
			return
		}
	}
	source := sub.ps.Channel()
	for {
		select {
		case <-done:
			return
		case raw, ok := <-source:
			if !ok {
				return
			}
			msg := pubsub.Message{Topic: topic, Payload: []byte(raw.Payload)}
			select {
			case out <- msg:
			case <-done:
				return
			default:
			}
		}
	}
}

func (p *PubSub) remove(sub *subscription) {
	p.mu.Lock()
	delete(p.subs, sub)
	p.mu.Unlock()
	sub.cancel()
}

// Close cancels every active subscription and rejects further calls.
func (p *PubSub) Close() error {
	if p.closed.Swap(true) {
		return nil
	}
	p.mu.Lock()
	pending := p.subs
	p.subs = nil
	p.mu.Unlock()

	for s := range pending {
		s.cancel()
	}
	return nil
}

func (p *PubSub) channel(topic string) string {
	if p.prefix == "" {
		return topic
	}
	return p.prefix + topic
}

var _ pubsub.PubSub = (*PubSub)(nil)
