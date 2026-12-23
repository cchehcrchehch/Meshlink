// Package mobile 是供 gomobile 绑定的 Android 入口。
// 宿主（VpnService）实现 TunProvider：拿到服务器分配的虚拟地址后建立 VPN，
// 并把 tun fd 交回 Go 核心。
package mobile

import (
	"context"
	"sync"

	"meshlink/internal/client"
	"meshlink/internal/profile"
)

// TunProvider 由 Android 端实现。Establish 返回 tun fd，失败返回负数。
// routes 为其他节点代理暴露的子网，逗号分隔的 CIDR。
type TunProvider interface {
	Establish(vip4 string, vip6 string, routes string) int
}

// Config 是节点配置，以 JSON 字符串传入，避免 gomobile 结构体绑定限制。
type Config struct {
	Name          string   `json:"name"`
	Servers       string   `json:"servers"`
	Relay         bool     `json:"relay"`
	NetworkName   string   `json:"network_name"`
	NetworkSecret string   `json:"network_secret"`
	Advertise     []string `json:"advertise"`
}

var (
	mu      sync.Mutex
	cancel  context.CancelFunc
	current *client.Client
)

// Run 启动组网节点，阻塞直到 Stop 或出错。返回空字符串表示正常退出。
func Run(provider TunProvider, configJSON string) string {
	var cfg Config
	p, err := profile.Parse([]byte(configJSON))
	if err != nil {
		return err.Error()
	}
	cfg = Config{
		Name:          p.Name,
		Servers:       p.Servers,
		Relay:         p.Relay,
		NetworkName:   p.NetworkName,
		NetworkSecret: p.NetworkSecret,
		Advertise:     p.Advertise,
	}
	if cfg.Name == "" {
		return "节点名不能为空"
	}

	mu.Lock()
	if cancel != nil {
		mu.Unlock()
		return "节点已在运行"
	}
	ctx, cancelFunc := context.WithCancel(context.Background())
	cancel = cancelFunc
	mu.Unlock()

	defer func() {
		mu.Lock()
		cancel = nil
		mu.Unlock()
	}()

	c := client.New(client.Options{
		Name:          cfg.Name,
		Servers:       cfg.Servers,
		Relay:         cfg.Relay,
		NetworkName:   cfg.NetworkName,
		NetworkSecret: cfg.NetworkSecret,
		Advertise:     cfg.Advertise,
	})
	mu.Lock()
	current = c
	mu.Unlock()
	defer func() {
		mu.Lock()
		current = nil
		mu.Unlock()
	}()
	if err := c.RunWithProvider(ctx, provider); err != nil {
		return err.Error()
	}
	return ""
}

// Status 返回当前节点状态 JSON（未运行时为 {}），供 Android 界面轮询。
func Status() string {
	mu.Lock()
	c := current
	mu.Unlock()
	if c == nil {
		return "{}"
	}
	return c.StatusJSON()
}

// Stop 停止正在运行的节点。
func Stop() {
	mu.Lock()
	if cancel != nil {
		cancel()
	}
	mu.Unlock()
}

// ExportProfile 校验并规范化配置 JSON，返回可分享的 .mlk 内容。
func ExportProfile(configJSON string) (string, error) {
	p, err := profile.Parse([]byte(configJSON))
	if err != nil {
		return "", err
	}
	data, err := p.Marshal()
	if err != nil {
		return "", err
	}
	return string(data), nil
}
