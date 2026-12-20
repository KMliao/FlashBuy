package app

import (
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"strconv"
)

func pay(c *gin.Context) {
	res := db.Model(&Order{}).Where("id=? and uid=? and status=? and expires>?", c.PostForm("id"), uid(c), "待支付", now()).Update("status", "已支付")
	if res.Error != nil || res.RowsAffected == 0 {
		fail(c, "订单已过期或状态改变")
		return
	}
	c.JSON(200, gin.H{"message": "模拟支付成功"})
}
func closeOrder(c *gin.Context) {
	ok, e := closePending(c.PostForm("id"), uid(c), false)
	if !ok || e != nil {
		fail(c, "无法取消该订单，请刷新订单状态")
		return
	}
	c.JSON(200, M{"message": "订单已取消，库存正在释放"})
}

// The conditional transition elects one winner among pay, cancel and expiry.
func closePending(id string, owner uint, expired bool) (bool, error) {
	changed := false
	e := db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&Order{}).Where("id=? AND status=?", id, "待支付")
		if expired {
			q = q.Where("expires<=?", now())
		} else {
			q = q.Where("uid=?", owner)
		}
		result := q.Updates(map[string]any{"status": "已关闭", "refund": true})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		var order Order
		if e := tx.Where("id=?", id).First(&order).Error; e != nil {
			return e
		}
		res := tx.Model(&Activity{}).Where("id=? AND stock<total", order.Aid).UpdateColumn("stock", gorm.Expr("stock+1"))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errors.New("inventory constraint failed")
		}
		changed = true
		return nil
	})
	return changed, e
}

func purchase(c *gin.Context) {
	if !limit.Allow() {
		c.JSON(429, gin.H{"error": "请求过于频繁"})
		return
	}
	n, err := strconv.Atoi(c.PostForm("id"))
	if err != nil || n <= 0 {
		fail(c, "无效场次")
		return
	}
	s, e := buy(uid(c), uint(n))
	if e != nil {
		fail(c, "服务暂不可用，请稍后重试")
		return
	}
	c.JSON(200, gin.H{"message": s})
}
