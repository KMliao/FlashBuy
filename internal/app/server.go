package app

import (
	"context"
	"crypto/rand"
	"embed"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"io/fs"
	"log"
	"net/http"
	"os"

	"sync"
	"time"
)

var ctx = context.Background()
var db *gorm.DB
var activityCache sync.Map
var r = redis.NewClient(&redis.Options{Addr: "127.0.0.1:16389"})
var secret = []byte(rand.Text() + rand.Text())
var limit = rate.NewLimiter(300, 100)

//go:embed web
var assets embed.FS

func now() int64                    { return time.Now().UnixMilli() }
func key(a uint) string             { return fmt.Sprintf("sale:%d", a) }
func uid(c *gin.Context) uint       { return c.GetUint("uid") }
func fail(c *gin.Context, s string) { c.AbortWithStatusJSON(400, gin.H{"error": s}) }
func dbConfig() *gorm.Config {
	return &gorm.Config{TranslateError: true, Logger: logger.New(log.Default(), logger.Config{LogLevel: logger.Warn, ParameterizedQueries: true, SlowThreshold: time.Second, IgnoreRecordNotFoundError: true})}
}
func setting(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func Run() {
	r = redis.NewClient(&redis.Options{Addr: setting("REDIS_ADDR", "127.0.0.1:16389")})
	brokerURL = setting("AMQP_URL", brokerURL)
	var e error
	db, e = gorm.Open(mysql.Open(setting("MYSQL_DSN", "flash:flashlocal@tcp(127.0.0.1:13316)/flashbuy?parseTime=true&charset=utf8mb4")), dbConfig())
	if e != nil {
		log.Fatal(e)
	}
	if e = migrateDB(); e != nil {
		log.Fatal(e)
	}
	if e = r.Ping(ctx).Err(); e != nil {
		log.Fatal(e)
	}
	if os.Getenv("FLASHBUY_DEMO_FAST") == "1" {
		ttl = 60_000
	}
	seedIfEmpty()
	go scheduler()
	go broker()
	go expire()
	addr := setting("HTTP_ADDR", "127.0.0.1:8090")
	log.Println("FlashBuy", addr)
	log.Fatal(router().Run(addr))
}
func router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	app := gin.New()
	app.Use(gin.Recovery(), func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
		c.Header("Cache-Control", "no-store")
	})
	web, _ := fs.Sub(assets, "web")
	app.StaticFS("/assets", http.FS(web))
	app.GET("/", func(c *gin.Context) {
		page, _ := assets.ReadFile("web/index.html")
		c.Data(200, "text/html; charset=utf-8", page)
	})
	app.POST("/login", credentials(false))
	app.POST("/register", credentials(true))
	app.GET("/catalog", publicCatalog)
	app.GET("/products/:sku", func(c *gin.Context) {
		p, err := store().Find(c.Request.Context(), c.Param("sku"))
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatus(503)
			return
		}
		if err != nil {
			c.JSON(404, M{"error": "商品不存在"})
			return
		}
		c.JSON(200, p)
	})
	api := app.Group("/api", auth)
	api.GET("/state", state)
	api.POST("/logout", logout)
	api.POST("/create", adminOnly, create)
	api.POST("/close", closeOrder)
	api.POST("/chat", limitAssistant, chat)
	api.POST("/confirm", confirm)
	api.POST("/cancel", cancel)
	api.POST("/pay", pay)
	api.POST("/buy", purchase)
	return app
}
