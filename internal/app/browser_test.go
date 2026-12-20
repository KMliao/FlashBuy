//go:build lab

package app

import (
	"crypto/rand"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Run in a separate process from TestLab: each owns its own background workers.
func TestBrowser(t *testing.T) {
	if os.Getenv("FLASHBUY_BROWSER") != "1" {
		t.Skip("explicit live-model opt-in required")
	}
	if os.Getenv("OPENCODE_API_KEY") == "" {
		t.Fatal("missing model key")
	}
	var e error
	db, e = gorm.Open(mysql.Open("flash:flashlocal@tcp(127.0.0.1:23316)/flashbuy?parseTime=true"), dbConfig())
	if e != nil {
		t.Fatal(e)
	}
	if e = migrateDB(); e != nil {
		t.Fatal(e)
	}
	r = redis.NewClient(&redis.Options{Addr: "127.0.0.1:26389"})
	brokerURL = "amqp://flash:flashlocal@127.0.0.1:25682/"
	// Keep browser identities separate from synthetic JWTs in the shared lab schema.
	if e = db.Exec("ALTER TABLE users AUTO_INCREMENT = 20000000").Error; e != nil {
		t.Fatal(e)
	}
	pass := rand.Text()
	admin, e := accounts().Register(ctx, "ops"+rand.Text()[:10], pass)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Model(&admin).Update("admin", true).Error; e != nil {
		t.Fatal(e)
	}
	go scheduler()
	go expire()
	go broker()
	srv := httptest.NewServer(router())
	defer srv.Close()
	cmd := exec.Command("node", "scripts/browser.cjs")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "OPENCODE_API_KEY=", "FLASHBUY_BASE="+srv.URL, "LAB_USER="+admin.Name, "LAB_PASS="+pass)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}
