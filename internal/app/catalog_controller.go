package app

import (
	"flashbuy/internal/catalog"
	"github.com/gin-gonic/gin"
	"log"
	"strconv"
)

func store() catalog.Service { return catalog.Service{DB: db, Cache: r} }
func seedIfEmpty() {
	products, err := store().List(ctx, true)
	if err != nil {
		log.Print(err)
		return
	}
	for i, p := range products {
		var count int64
		if db.Model(&Activity{}).Where("product_id=? AND `end` > ?", p.ID, now()).Count(&count).Error != nil || count > 0 {
			continue
		}
		a, e := store().Publish(ctx, p.SKU, 10+i*3, []int{0, 300, 0, 600, 0, 900, 1200, 1500, 1800}[i%9])
		if e != nil {
			log.Print(e)
			return
		}
		activityCache.Store(a.ID, a)
	}
}
func create(c *gin.Context) {
	delay, e := strconv.Atoi(c.PostForm("delay"))
	stock, err := strconv.Atoi(c.PostForm("stock"))
	if e != nil || err != nil {
		fail(c, "库存与开抢时间必须是整数")
		return
	}
	a, e := store().Publish(c.Request.Context(), c.PostForm("product"), stock, delay)
	if e != nil {
		fail(c, e.Error())
		return
	}
	activityCache.Store(a.ID, a)
	c.JSON(200, a)
}
func publicCatalog(c *gin.Context) { respond(c, false) }
func state(c *gin.Context)         { respond(c, true) }
func respond(c *gin.Context, personal bool) {
	var sales []Activity
	if db.Where("`end` > ?", now()).Order("`start`").Find(&sales).Error != nil {
		fail(c, "活动查询失败")
		return
	}
	snap := snapshotFor(uid(c), sales)
	products, err := store().List(c.Request.Context(), false)
	if err != nil {
		fail(c, "商品查询失败")
		return
	}
	out := M{"products": products, "activities": sales, "snapshot": snap, "now": now()}
	if personal {
		var tasks []Task
		var orders []Order
		if db.Where("uid=?", uid(c)).Order("id desc").Find(&tasks).Error != nil || db.Where("uid=?", uid(c)).Order("expires desc").Find(&orders).Error != nil {
			fail(c, "个人记录查询失败")
			return
		}
		info := identity(c)
		out["user"] = User{ID: uid(c), Name: info.Name, Admin: info.Admin}
		out["mode"] = mode()
		out["tasks"] = tasks
		out["orders"] = orders
		ids := []uint{}
		for _, t := range tasks {
			ids = append(ids, t.Aid)
		}
		for _, o := range orders {
			ids = append(ids, o.Aid)
		}
		var history []Activity
		if len(ids) > 0 && db.Where("id IN ?", ids).Find(&history).Error != nil {
			fail(c, "历史记录查询失败")
			return
		}
		out["history"] = history
	}
	if !personal || !identity(c).Admin {
		for _, k := range []string{"pending", "waiting", "running"} {
			delete(snap, k)
		}
	}
	c.JSON(200, out)
}

func migrateDB() error {
	if err := db.AutoMigrate(&User{}, &Activity{}, &Task{}, &Order{}); err != nil {
		return err
	}
	return store().Migrate()
}
