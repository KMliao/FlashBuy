//go:build lab

package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Run alone against the lab services. Advance the script's input clock,
// not the Redis server clock, to test a long outage without sleeping.
func TestOrderBatch(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var err error
	db, err = gorm.Open(mysql.Open("flash:flashlocal@tcp(127.0.0.1:23316)/flashbuy?parseTime=true"), dbConfig())
	check(err)
	check(migrateDB())
	r = redis.NewClient(&redis.Options{Addr: "127.0.0.1:26389"})
	a, err := store().Publish(ctx, "buds", 3, 0)
	check(err)
	b, err := store().Publish(ctx, "watch", 1, 0)
	check(err)
	id := func(u, aid uint) string { return fmt.Sprintf("%d:%d", u, aid) }
	x, y, z, other := id(8, a.ID), id(9, a.ID), id(10, a.ID), id(8, b.ID)
	for _, u := range []uint{8, 9, 10} {
		msg, e := buy(u, a.ID)
		check(e)
		if msg != "排队处理中" {
			t.Fatal(msg)
		}
	}
	_, err = buy(8, b.ID)
	check(err)
	start := now()
	attempts := []int{}
	for seconds := 0; seconds <= 300; seconds++ {
		delay, e := claimAttempt(x, start+int64(seconds)*time.Second.Milliseconds())
		check(e)
		if delay > 0 {
			attempts = append(attempts, seconds)
		}
	}
	if fmt.Sprint(attempts) != "[0 15 45 105 225]" {
		t.Fatal(attempts)
	}
	t.Logf("synthetic 0..300 s inclusive: fixed 15s = 21 slots, backoff slots=%v", attempts)
	check(settleBatch([]string{x}))
	delay, e := claimAttempt(x, start+999000)
	check(e)
	if delay != 0 || r.HExists(ctx, retryKey, x).Val() {
		t.Fatal("stale claim")
	}
	// Force an inventory mismatch after pre-reservation.
	check(db.Model(&Activity{}).Where("id=?", a.ID).Update("stock", 1).Error)
	incoming := []string{x, y, y, other, z}
	check(settleBatch(incoming))
	check(settleBatch(incoming))
	for k, want := range map[string]string{x: "待支付", y: "待支付", other: "待支付", z: "库存不足"} {
		var o Order
		check(db.Where("id=?", k).First(&o).Error)
		if o.Status != want {
			t.Fatal(k, o.Status)
		}
		if r.ZScore(ctx, "pending", k).Err() != redis.Nil {
			t.Fatal("missing cleanup", k)
		}
	}
	for _, aid := range []uint{a.ID, b.ID} {
		var row Activity
		check(db.First(&row, aid).Error)
		if row.Stock != 0 {
			t.Fatal("unexpected remaining", row.Stock)
		}
	}
	t.Log("mixed activities, repeated delivery, duplicate ID, stock shortage, retry cleanup PASS")
}
