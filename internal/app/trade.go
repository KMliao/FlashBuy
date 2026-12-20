package app

import (
	"context"
	"errors"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
	"log"
	"time"
)

var ttl int64 = 900000

const reserve = `
if redis.call('exists',KEYS[1])==0 then return -1 end
if redis.call('sismember',KEYS[2],ARGV[1])==1 then return 2 end
if tonumber(redis.call('get',KEYS[1]))<=0 then return 1 end
redis.call('decr',KEYS[1])
redis.call('sadd',KEYS[2],ARGV[1])
redis.call('zadd',KEYS[3],ARGV[2],ARGV[1])
return 0`

func buy(u, a uint) (string, error) {
	var sale Activity
	if cached, ok := activityCache.Load(a); ok {
		sale = cached.(Activity)
	} else {
		if e := db.First(&sale, a).Error; e != nil {
			return "", e
		}
		activityCache.Store(a, sale)
	}
	k := key(a)
	id := fmt.Sprintf("%d:%d", u, a)
	t := now()
	if t < sale.Start {
		return "尚未开始", nil
	}
	if t >= sale.End {
		return "活动已结束", nil
	}
	n, e := r.Eval(ctx, reserve, []string{k, k + ":users", "pending"}, id, t).Int()
	if e != nil || n < 0 {
		return "", errors.New("inventory unavailable")
	}
	return []string{"排队处理中", "已售罄", "已参与，请查看订单"}[n], nil
}

const queue = "flashbuy.orders"

var brokerURL = "amqp://flash:flashlocal@127.0.0.1:15682/"
var beforeAck func() error

func broker() { runBroker(batchLimit) }
func runBroker(size int) {
	for {
		if e := connect(size); e != nil {
			log.Println("MQ", e)
		}
		time.Sleep(2 * time.Second)
	}
}
func connect(size int) error {
	conn, e := amqp.Dial(brokerURL)
	if e != nil {
		return e
	}
	defer conn.Close()
	pub, e := conn.Channel()
	if e != nil {
		return e
	}
	if _, e = pub.QueueDeclare(queue, true, false, false, false, nil); e != nil {
		return e
	}
	if e = pub.Confirm(false); e != nil {
		return e
	}
	sub, e := conn.Channel()
	if e != nil {
		return e
	}
	if e = sub.Qos(100, 0, false); e != nil {
		return e
	}
	msgs, e := sub.Consume(queue, "", false, false, false, false, nil)
	if e != nil {
		return e
	}

	errs := make(chan error, 1)
	go func() { errs <- consumeOrders(msgs, size) }()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case e := <-errs:
			return e
		case <-tick.C:
			ids, e := r.ZRangeByScore(ctx, "pending", zrange(now(), 100)).Result()
			if e != nil {
				return e
			}
			acks := make([]*amqp.DeferredConfirmation, 0, len(ids))
			for _, id := range ids {
				delay, err := claimAttempt(id, now())
				if err != nil {
					return err
				}
				if delay == 0 {
					continue
				}
				ack, e := pub.PublishWithDeferredConfirm("", queue, true, false, amqp.Publishing{DeliveryMode: amqp.Persistent, MessageId: id, Body: []byte(id)})
				if e != nil {
					return e
				}
				acks = append(acks, ack)
			}
			for _, ack := range acks {
				wait, cancel := context.WithTimeout(ctx, 5*time.Second)
				ok, e := ack.WaitContext(wait)
				cancel()
				if e != nil || !ok {
					return errors.New("publish unconfirmed")
				}
			}
		}
	}
}
func expire() {
	for {
		time.Sleep(time.Second)
		var rows []Order
		if e := db.Where("(status=? AND expires<=?) OR refund=1", "待支付", now()).Limit(100).Find(&rows).Error; e != nil {
			continue
		}
		for _, o := range rows {
			if !o.Refund {
				if _, e := closePending(o.ID, 0, true); e != nil {
					log.Println(e)
				}
				continue
			}
			k := key(o.Aid)
			e := r.Eval(ctx, `
 if redis.call('exists',KEYS[1])==0 then return redis.error_reply('missing stock') end
 if redis.call('sadd',KEYS[2],ARGV[1])==1 then redis.call('incr',KEYS[1]) end
 return 1`, []string{k, k + ":released"}, o.ID).Err()
			if e == nil {
				db.Model(&o).Update("refund", false)
			}
		}
	}
}
