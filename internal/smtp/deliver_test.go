package smtp

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/mawtemail/mawtemail/internal/storage"
	"github.com/mawtemail/mawtemail/internal/store"
)

func TestIsDNSBLSpam(t *testing.T) {
	r := &Router{}

	// 未配置 RBL → 不查询
	if r.isDNSBLSpam(context.Background(), net.ParseIP("203.0.113.7")) {
		t.Error("未配置 RBL 不应命中")
	}
	r.rbls = []string{"example.invalid"}

	// nil IP → 不查询(已认证/Webmail 发送场景)
	if r.isDNSBLSpam(context.Background(), nil) {
		t.Error("nil IP 不应命中")
	}
	// 查询不存在的 RBL 域名 → 不命中(返回 false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if r.isDNSBLSpam(ctx, net.ParseIP("203.0.113.7")) {
		t.Error("不存在的 RBL 不应命中")
	}
}

// 编译期验证:Router 依赖的 store/storage 类型可实例化(防止签名漂移)。
var _ = (*Router)(nil)
var _ = storage.New
var _ = store.Open
