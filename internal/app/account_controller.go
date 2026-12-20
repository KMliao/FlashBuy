package app

import (
	"strings"
	"time"

	"flashbuy/internal/account"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

func accounts() account.Service { return account.Service{DB: db, Cache: r, Secret: secret} }

var entryLimit = rate.NewLimiter(rate.Every(time.Second), 12)

func credentials(register bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !entryLimit.Allow() {
			c.JSON(429, M{"error": "尝试过于频繁，请稍后重试"})
			return
		}
		svc := accounts()
		action := svc.Login
		if register {
			action = svc.Register
		}
		u, e := action(c.Request.Context(), c.PostForm("name"), c.PostForm("password"))
		if e != nil {
			fail(c, e.Error())
			return
		}
		token, e := svc.Issue(u)
		if e != nil {
			fail(c, "登录失败")
			return
		}
		c.JSON(200, M{"token": token, "user": u})
	}
}
func auth(c *gin.Context) {
	raw, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok {
		c.AbortWithStatusJSON(401, M{"error": "请先登录"})
		return
	}
	claims, id, e := accounts().Verify(c.Request.Context(), raw)
	if e == account.ErrUnavailable {
		c.AbortWithStatusJSON(503, M{"error": e.Error()})
		return
	}
	if e != nil {
		c.AbortWithStatusJSON(401, M{"error": "登录已过期，请重新登录"})
		return
	}
	c.Set("uid", id)
	c.Set("claims", claims)
}
func identity(c *gin.Context) *account.Claims { return c.MustGet("claims").(*account.Claims) }
func adminOnly(c *gin.Context) {
	if !identity(c).Admin {
		c.AbortWithStatusJSON(403, M{"error": "仅管理员可以发布场次"})
	}
}
func logout(c *gin.Context) {
	if accounts().Logout(c.Request.Context(), identity(c)) != nil {
		fail(c, "退出失败，请重试")
		return
	}
	c.JSON(200, M{"message": "已退出"})
}
