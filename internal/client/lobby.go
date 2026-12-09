package client

import (
	"context"
	"net"
	"strconv"
	"time"

	"meshlink/internal/lobby"
)

// startLobby 在虚拟网段上启用控制台、聊天室与文件共享。
func (c *Client) startLobby(ctx context.Context) {
	if c.uiAddr == "" && !c.chatEnabled && c.shareDir == "" {
		return
	}
	cfg := lobby.Config{UIAddr: c.uiAddr, ShareDir: c.shareDir}
	if c.selfVIP != nil {
		vip := c.selfVIP.String()
		if c.chatEnabled {
			cfg.ChatAddr = net.JoinHostPort(vip, strconv.Itoa(c.chatPort))
		}
		if c.shareDir != "" {
			cfg.ShareAddr = net.JoinHostPort(vip, strconv.Itoa(c.sharePort))
		}
	}
	lobby.Start(ctx, c, cfg)
}

// SelfInfo 实现 lobby.Provider。
func (c *Client) SelfInfo() lobby.Info {
	c.mu.RLock()
	defer c.mu.RUnlock()
	info := lobby.Info{Name: c.name, Tun: c.tunName}
	if c.selfVIP != nil {
		info.VIP = c.selfVIP.String()
	}
	if c.selfVIP6 != nil {
		info.VIP6 = c.selfVIP6.String()
	}
	if c.tun != nil {
		info.Tun = c.tun.Name()
	}
	return info
}

// PeerViews 实现 lobby.Provider，按当前直连/中继状态给出路径描述。
func (c *Client) PeerViews() []lobby.PeerView {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make([]lobby.PeerView, 0, len(c.peers))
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
		view := lobby.PeerView{
			Name:      p.info.Name,
			Path:      path,
			RTTMillis: p.rtt.Milliseconds(),
			Routes:    p.info.Routes,
		}
		if p.vip != nil {
			view.VIP = p.vip.String()
		}
		if p.vip6 != nil {
			view.VIP6 = p.vip6.String()
		}
		out = append(out, view)
	}
	return out
}
