package pubsub

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"chatService/internal/domain"
	pb "chatService/proto"

	"github.com/go-redis/redis/v8"
	"go.uber.org/zap"
)

type Broker struct {
	rdb    *redis.Client
	subs   map[int64]map[string]chan *pb.Message
	mu     sync.RWMutex
	ctx    context.Context
	cancel context.CancelFunc
}

var broker *Broker

func NewBroker(rdb *redis.Client) *Broker {
	ctx, cancel := context.WithCancel(context.Background())
	b := &Broker{
		rdb:    rdb,
		subs:   make(map[int64]map[string]chan *pb.Message),
		ctx:    ctx,
		cancel: cancel,
	}
	b.start()
	broker = b
	return b
}
func GetBroker() *Broker { return broker }

func (b *Broker) start() {
	pubsub := b.rdb.PSubscribe(b.ctx, "room:*")
	go func() {
		ch := pubsub.Channel()
		for msg := range ch {
			var m pb.Message
			if err := json.Unmarshal([]byte(msg.Payload), &m); err != nil {
				zap.L().Error("invalid pubsub payload", zap.Error(err))
				continue
			}
			var roomID int64
			_, err := fmt.Sscanf(msg.Channel, "room:%d", &roomID)
			if err != nil {
				zap.L().Error("invalid channel", zap.String("chan", msg.Channel))
				continue
			}
			b.mu.RLock()
			mmap := b.subs[roomID]
			for _, ch := range mmap {
				select {
				case ch <- &m:
				default:
				}
			}
			b.mu.RUnlock()
		}
	}()
}

func (b *Broker) Subscribe(roomID int64, sid string) <-chan *pb.Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.subs[roomID]; !ok {
		b.subs[roomID] = make(map[string]chan *pb.Message)
	}
	ch := make(chan *pb.Message, 32)
	b.subs[roomID][sid] = ch
	return ch
}

func (b *Broker) Unsubscribe(roomID int64, sid string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if mmap, ok := b.subs[roomID]; ok {
		if ch, ok2 := mmap[sid]; ok2 {
			close(ch)
			delete(mmap, sid)
		}
	}
}

// PublishMessage: publish realtime and also save to history list (LPUSH + LTRIM).
// Best-effort: if saving history fails we log but don't fail the overall operation.
func (b *Broker) PublishMessage(ctx context.Context, roomID int64, m *pb.Message) error {
	js, _ := json.Marshal(m)

	// publish (realtime)
	res := b.rdb.Publish(ctx, fmt.Sprintf("room:%d", roomID), js)
	if err := res.Err(); err != nil {
		return err
	}
	// optional: log number of subscribers
	if n, err := res.Result(); err == nil {
		zap.L().Info("published message", zap.Int64("room_id", roomID), zap.Int64("subscribers", n))
	}

	// save to history list (LPUSH newest-first) - best-effort
	if err := b.saveHistory(ctx, roomID, js); err != nil {
		zap.L().Error("save history failed", zap.Error(err), zap.Int64("room_id", roomID))
	}
	return nil
}

func (b *Broker) saveHistory(ctx context.Context, roomID int64, js []byte) error {
	if b == nil || b.rdb == nil {
		return fmt.Errorf("redis client not configured")
	}
	key := fmt.Sprintf("room:%d:history", roomID)
	pipe := b.rdb.Pipeline()
	pipe.LPush(ctx, key, js)
	// keep last 1000 messages
	pipe.LTrim(ctx, key, 0, 999)
	_, err := pipe.Exec(ctx)
	return err
}

// SaveHistory convenience wrapper
func (b *Broker) SaveHistory(ctx context.Context, roomID int64, pm *pb.Message) error {
	js, err := json.Marshal(pm)
	if err != nil {
		return err
	}
	return b.saveHistory(ctx, roomID, js)
}

// GetHistory tries to read up to 'limit' newest messages from Redis.
// Returns nil, nil to indicate "cache miss" (empty or redis error).
// Returns messages ordered newest-first.
func (b *Broker) GetHistory(ctx context.Context, roomID int64, limit int) ([]domain.Message, error) {
	if b == nil || b.rdb == nil {
		return nil, nil
	}
	key := fmt.Sprintf("room:%d:history", roomID)
	vals, err := b.rdb.LRange(ctx, key, 0, int64(limit-1)).Result()
	if err != nil {
		zap.L().Warn("redis LRANGE failed", zap.Error(err), zap.Int64("room_id", roomID))
		return nil, nil
	}
	if len(vals) == 0 {
		return nil, nil
	}
	msgs := make([]domain.Message, 0, len(vals))
	for _, v := range vals {
		var pm pb.Message
		if err := json.Unmarshal([]byte(v), &pm); err != nil {
			zap.L().Warn("invalid history entry in redis", zap.Error(err))
			continue
		}
		var created time.Time
		if pm.CreatedAt != "" {
			if t, err := time.Parse(time.RFC3339, pm.CreatedAt); err == nil {
				created = t
			}
		}
		msgs = append(msgs, domain.Message{
			ID:        pm.Id,
			RoomID:    pm.RoomId,
			UserID:    pm.UserId,
			Content:   pm.Content,
			CreatedAt: created,
		})
		if len(msgs) >= limit {
			break
		}
	}
	if len(msgs) == 0 {
		return nil, nil
	}
	return msgs, nil
}

// Cancel stops broker's goroutine.
func (b *Broker) Cancel() {
	if b == nil || b.cancel == nil {
		return
	}
	b.cancel()
}
