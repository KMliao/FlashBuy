package app

import (
	"errors"
	"fmt"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	batchLimit  = 50
	batchWindow = 50 * time.Millisecond
	retryKey    = "pending:attempts"
)

// Claim only a live, due member. Tracking the attempt before publishing
// also covers crashes between reserving a delivery and receiving a confirm.
var scheduleAttempt = redis.NewScript(`
local score = redis.call('zscore', KEYS[1], ARGV[1])
if not score or tonumber(score)>tonumber(ARGV[2]) then return 0 end
local attempt = redis.call('hincrby', KEYS[2], ARGV[1], 1)
local delay = 15000 * 2 ^ math.min(attempt - 1, 3)
redis.call('zadd', KEYS[1], tonumber(ARGV[2]) + delay, ARGV[1])
return delay`)

func claimAttempt(id string, t int64) (int64, error) {
	return scheduleAttempt.Run(ctx, r, []string{"pending", retryKey}, id, t).Int64()
}

var clearAttempts = redis.NewScript(`
redis.call('zrem', KEYS[1], unpack(ARGV))
return redis.call('hdel', KEYS[2], unpack(ARGV))`)

// Only one consumer reads this channel. The timer starts with the first
// delivery and never moves when another message arrives.
func consumeOrders(msgs <-chan amqp.Delivery, limit int) error {
	for first := range msgs {
		batch := []amqp.Delivery{first}
		timer := time.NewTimer(batchWindow)
	collect:
		for len(batch) < limit {
			select {
			case m, ok := <-msgs:
				if !ok {
					timer.Stop()
					return errors.New("consumer closed during collection")
				}
				batch = append(batch, m)
			case <-timer.C:
				break collect
			}
		}
		timer.Stop()
		ids := make([]string, len(batch))
		for i, m := range batch {
			ids[i] = string(m.Body)
		}
		if err := settleBatch(ids); err != nil {
			return err
		}
		if beforeAck != nil {
			if err := beforeAck(); err != nil {
				return err
			}
		}
		// All deliveries up to this tag on this dedicated channel have committed.
		if err := batch[len(batch)-1].Ack(true); err != nil {
			return err
		}
	}
	return errors.New("consumer closed")
}

func settleBatch(ids []string) error {
	groups := make(map[uint][]Order)
	var activities []uint
	seen := make(map[string]bool)
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		var o Order
		if n, e := fmt.Sscanf(id, "%d:%d", &o.UID, &o.Aid); e != nil || n != 2 || fmt.Sprintf("%d:%d", o.UID, o.Aid) != id {
			continue
		}
		o.ID = id
		if len(groups[o.Aid]) == 0 {
			activities = append(activities, o.Aid)
		}
		groups[o.Aid] = append(groups[o.Aid], o)
	}
	for _, aid := range activities {
		if err := settleActivity(aid, groups[aid]); err != nil {
			return err
		}
	}
	return nil
}

// Each activity commits separately. Replaying an earlier committed group
// after a later group fails is safe, including already closed orders.
func settleActivity(aid uint, orders []Order) error {
	ids := make([]string, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		var a Activity
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&a, aid).Error; err != nil {
			return err
		}
		var existing []string
		if err := tx.Model(&Order{}).Where("id IN ?", ids).Pluck("id", &existing).Error; err != nil {
			return err
		}
		done := make(map[string]bool, len(existing))
		for _, id := range existing {
			done[id] = true
		}
		fresh := make([]Order, 0, len(orders))
		for _, o := range orders {
			if !done[o.ID] {
				fresh = append(fresh, o)
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		take := min(max(a.Stock, 0), len(fresh))
		if take > 0 {
			res := tx.Model(&Activity{}).Where("id=? AND stock>=?", aid, take).UpdateColumn("stock", gorm.Expr("stock-?", take))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return errors.New("batch inventory constraint failed")
			}
		}
		expires := now() + ttl
		for i := range fresh {
			fresh[i].Status = "待支付"
			if i >= take {
				fresh[i].Status = "库存不足"
			}
			fresh[i].Price = a.Price
			fresh[i].Expires = expires
		}
		return tx.Create(&fresh).Error
	})
	if err != nil {
		return err
	}
	return clearAttempts.Run(ctx, r, []string{"pending", retryKey}, ids).Err()
}
