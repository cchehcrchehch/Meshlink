// Package mobile 是供 gomobile 绑定的 Android 入口。
// 宿主（VpnService）实现 TunProvider：拿到服务器分配的虚拟地址后建立 VPN，
// 并把 tun fd 交回 Go 核心。
package mobile

import (
	"context"
	"encoding/json"
	"sync"

	"meshlink/internal/client"
)

// TunProvider 由 Android 端实现。Establish 返回 tun fd，失败返回负数。
type TunProvider interface {
	Establish(vip4 string, vip6 string) int
}

// Config 是节点配置，以 JSON 字符串传入，避免 gomobile 结构体绑定限制。
type Config struct {
	Name    string `json:"name"`
	Servers string `json:"servers"`
	Relay   bool   `json:"relay"`
}

var (
	mu     sync.Mutex
	cancel context.CancelFunc
)

// Run 启动组网节点，阻塞直到 Stop 或出错。返回空字符串表示正常退出。
func Run(provider TunProvider, configJSON string) string {
	var cfg Config
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return "配置解析失败: " + err.Error()
	}
	if cfg.Name == "" || cfg.Servers == "" {
		return "节点名和服务器地址不能为空"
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

	c := client.New(cfg.Name, cfg.Servers, "", cfg.Relay)
	if err := c.RunWithProvider(ctx, provider); err != nil {
		return err.Error()
	}
	return ""
}

// Stop 停止正在运行的节点。
func Stop() {
	mu.Lock()
	if cancel != nil {
		cancel()
	}
	mu.Unlock()
}
