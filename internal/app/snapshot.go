package app

import (
	"fmt"
	"github.com/redis/go-redis/v9"
)

// All counters are observations, never the authority for accepting an order.
func snapshotFor(u uint, sales []Activity) M {
	p := r.Pipeline()
	waiting := p.ZCard(ctx, "waiting")
	running := p.ZCard(ctx, "processing")
	pending := p.ZCard(ctx, "pending")
	stocks := map[uint]*redis.StringCmd{}
	mine := map[uint]*redis.FloatCmd{}
	for _, a := range sales {
		stocks[a.ID] = p.Get(ctx, key(a.ID))
		mine[a.ID] = p.ZScore(ctx, "pending", fmt.Sprintf("%d:%d", u, a.ID))
	}
	if _, e := p.Exec(ctx); e != nil && e != redis.Nil {
		return M{"online": false}
	}
	left := map[uint]int{}
	queued := []uint{}
	for id, s := range stocks {
		if n, e := s.Int(); e == nil {
			left[id] = n
		}
		if mine[id].Err() == nil {
			queued = append(queued, id)
		}
	}
	return M{"online": true, "waiting": waiting.Val(), "running": running.Val(), "pending": pending.Val(), "stocks": left, "mine": queued}
}
