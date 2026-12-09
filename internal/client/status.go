package client

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

type statusSelf struct {
	Name         string `json:"name"`
	VIP          string `json:"vip"`
	VIP6         string `json:"vip6,omitempty"`
	Tun          string `json:"tun"`
	UptimeSecond int64  `json:"uptime_seconds"`
	BytesUp      uint64 `json:"bytes_up"`
	BytesDown    uint64 `json:"bytes_down"`
	PacketsUp    uint64 `json:"packets_up"`
	PacketsDown  uint64 `json:"packets_down"`
}

type statusPeer struct {
	Name      string   `json:"name"`
	VIP       string   `json:"vip"`
	VIP6      string   `json:"vip6,omitempty"`
	Path      string   `json:"path"`
	RTTMillis int64    `json:"rtt_ms"`
	Routes    []string `json:"routes,omitempty"`
}

type statusPayload struct {
	Self  statusSelf   `json:"self"`
	Peers []statusPeer `json:"peers"`
}

func (c *Client) countUp(n int) {
	atomic.AddUint64(&c.bytesUp, uint64(n))
	atomic.AddUint64(&c.packetsUp, 1)
}

func (c *Client) countDown(n int) {
	atomic.AddUint64(&c.bytesDown, uint64(n))
	atomic.AddUint64(&c.packetsDown, 1)
}

// serveStatus 提供只读的本地状态接口，供脚本或外部监控读取。
func (c *Client) serveStatus(ctx context.Context) {
	mux := http.NewServeMux()
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(c.statusSnapshot())
	})
	ln, err := net.Listen("tcp", c.statusAddr)
	if err != nil {
		log.Printf("状态接口监听 %s 失败: %v", c.statusAddr, err)
		return
	}
	srv := &http.Server{Handler: mux}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	log.Printf("状态接口已启动: http://%s/status", c.statusAddr)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Printf("状态接口退出: %v", err)
	}
}

// StatusJSON 返回当前运行状态的 JSON 字符串，供宿主轮询展示。
func (c *Client) StatusJSON() string {
	data, err := json.Marshal(c.statusSnapshot())
	if err != nil {
		return "{}"
	}
	return string(data)
}

func (c *Client) statusSnapshot() statusPayload {
	c.mu.RLock()
	defer c.mu.RUnlock()

	self := statusSelf{
		Name:         c.name,
		Tun:          c.tunName,
		UptimeSecond: int64(time.Since(c.startedAt).Seconds()),
		BytesUp:      atomic.LoadUint64(&c.bytesUp),
		BytesDown:    atomic.LoadUint64(&c.bytesDown),
		PacketsUp:    atomic.LoadUint64(&c.packetsUp),
		PacketsDown:  atomic.LoadUint64(&c.packetsDown),
	}
	if c.selfVIP != nil {
		self.VIP = c.selfVIP.String()
	}
	if c.selfVIP6 != nil {
		self.VIP6 = c.selfVIP6.String()
	}
	if c.tun != nil {
		self.Tun = c.tun.Name()
	}

	peers := make([]statusPeer, 0, len(c.peers))
	for _, p := range c.peers {
		path := "server"
		if p.directAddr != nil && time.Since(p.lastDirect) < directTimeout {
			path = "direct"
		} else {
			for _, r := range c.peers {
				if r == p || !r.isRelay || r.directAddr == nil {
					continue
				}
				if time.Since(r.lastDirect) < directTimeout {
					path = "relay:" + r.info.Name
					break
				}
			}
		}
		peer := statusPeer{Name: p.info.Name, Path: path, RTTMillis: p.rtt.Milliseconds(), Routes: p.info.Routes}
		if p.vip != nil {
			peer.VIP = p.vip.String()
		}
		if p.vip6 != nil {
			peer.VIP6 = p.vip6.String()
		}
		peers = append(peers, peer)
	}
	return statusPayload{Self: self, Peers: peers}
}
