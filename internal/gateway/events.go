package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/benjsicam/fullstack-react-golang-rest-microservices/internal/platform/logging"
)

// The topics of the live events.
const (
	TopicPostAdded    = "post-added"
	TopicCommentAdded = "comment-added"
)

const (
	// HeartbeatInterval is how often an open stream gets a comment, so that proxies do not close it for being idle.
	HeartbeatInterval = 25 * time.Second
	// RetryAfterDrop is how long a client waits before reconnecting a stream that dropped (the retry field).
	RetryAfterDrop = 3 * time.Second
	// subscriberBuffer is how many events a slow stream may fall behind before it misses some.
	subscriberBuffer = 64
)

// EventBus carries live events (a post or a comment added) to the streams of every gateway replica, over Redis
// pub/sub. A replica subscribes to a topic's channel while it has a stream open on it, once however many streams
// there are.
type EventBus struct {
	redis  redis.UniversalClient
	prefix string
	logger *slog.Logger

	mu     sync.Mutex
	topics map[string]*topic
}

// topic is a channel this replica subscribes to, and the streams it delivers to.
type topic struct {
	pubsub      *redis.PubSub
	subscribers map[chan []byte]struct{}
}

// NewEventBus is a bus whose channels are named prefix + topic.
func NewEventBus(client redis.UniversalClient, prefix string, logger *slog.Logger) *EventBus {
	return &EventBus{redis: client, prefix: prefix, logger: logger, topics: map[string]*topic{}}
}

// Publish sends a record to every subscriber of the topic, on every replica, as protobuf JSON.
func (b *EventBus) Publish(ctx context.Context, name string, record proto.Message) error {
	data, err := protojson.Marshal(record)
	if err != nil {
		return err
	}

	return b.redis.Publish(ctx, b.prefix+name, data).Err()
}

// Subscribe delivers the events of a topic, from now on, until unsubscribe is called.
func (b *EventBus) Subscribe(ctx context.Context, name string) (<-chan []byte, func(), error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	t, ok := b.topics[name]
	if !ok {
		pubsub := b.redis.Subscribe(ctx, b.prefix+name)
		// Waits for the subscription, so that an event published once the stream is open is not missed
		if _, err := pubsub.Receive(ctx); err != nil {
			_ = pubsub.Close()

			return nil, nil, err
		}

		t = &topic{pubsub: pubsub, subscribers: map[chan []byte]struct{}{}}
		b.topics[name] = t

		go b.deliver(t)
	}

	events := make(chan []byte, subscriberBuffer)
	t.subscribers[events] = struct{}{}

	var once sync.Once

	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()

			delete(t.subscribers, events)

			if len(t.subscribers) == 0 && b.topics[name] == t {
				delete(b.topics, name)
				_ = t.pubsub.Close()
			}
		})
	}

	return events, unsubscribe, nil
}

// deliver passes a topic's messages on to its subscribers, until its subscription closes.
func (b *EventBus) deliver(t *topic) {
	for message := range t.pubsub.Channel() {
		b.mu.Lock()

		for subscriber := range t.subscribers {
			select {
			case subscriber <- []byte(message.Payload):
			default:
				b.logger.Warn("Event dropped for a slow stream", slog.String("channel", message.Channel))
			}
		}

		b.mu.Unlock()
	}
}

// Streams are the Server-Sent Events streams open on this replica, which end when the gateway shuts down.
type Streams struct {
	mu     sync.Mutex
	closed bool
	done   chan struct{}
	logger *slog.Logger
}

// NewStreams is the streams of a gateway.
func NewStreams(logger *slog.Logger) *Streams {
	return &Streams{done: make(chan struct{}), logger: logger}
}

// Close ends every stream, before the HTTP server shuts down (which waits for every response to end).
func (s *Streams) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.closed {
		s.closed = true
		close(s.done)
	}
}

// formatEvent is one event in the text/event-stream format. JSON has no line breaks, so the data takes one line.
func formatEvent(name string, data []byte) string {
	return fmt.Sprintf("event: %s\ndata: %s\n\n", name, data)
}

// Stream answers a request with a stream of events, which browsers read with EventSource, until the client goes away
// or the gateway shuts down. Each event that the bus delivers is turned into the data of a stream event by render,
// which returns nil to skip it; an event it fails on is logged and skipped.
func (s *Streams) Stream(ctx context.Context, bus *EventBus, name string, render func(context.Context, []byte) (any, error)) (*huma.StreamResponse, error) {
	events, unsubscribe, err := bus.Subscribe(ctx, name)
	if err != nil {
		return nil, err
	}

	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		defer unsubscribe()

		hctx.SetHeader("Content-Type", "text/event-stream; charset=utf-8")
		hctx.SetHeader("Cache-Control", "no-cache, no-transform")
		hctx.SetHeader("Connection", "keep-alive")
		// nginx must pass events on at once, not buffer them
		hctx.SetHeader("X-Accel-Buffering", "no")
		hctx.SetStatus(http.StatusOK)

		writer := hctx.BodyWriter()

		responseWriter, ok := writer.(http.ResponseWriter)
		if !ok {
			return
		}

		controller := http.NewResponseController(responseWriter)
		// A stream outlives the server's write timeout
		_ = controller.SetWriteDeadline(time.Time{})

		write := func(text string) bool {
			if _, err := writer.Write([]byte(text)); err != nil {
				return false
			}

			return controller.Flush() == nil
		}

		if !write(fmt.Sprintf("retry: %d\n\n", RetryAfterDrop.Milliseconds())) {
			return
		}

		heartbeat := time.NewTicker(HeartbeatInterval)
		defer heartbeat.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-s.done:
				return
			case <-heartbeat.C:
				if !write(": ping\n\n") {
					return
				}
			case event := <-events:
				data, err := render(ctx, event)
				if err != nil {
					s.logger.WarnContext(ctx, "Event not sent", logging.Err(err))

					continue
				}

				if data == nil {
					continue
				}

				encoded, err := json.Marshal(data)
				if err != nil || !write(formatEvent(name, encoded)) {
					return
				}
			}
		}
	}}, nil
}
