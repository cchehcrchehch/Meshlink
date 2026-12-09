// Package client 实现组网节点：注册、打洞、虚拟网卡收发与加密转发。
package client

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"meshlink/internal/auth"
	"meshlink/internal/proto"
	"meshlink/internal/secure"
	"meshlink/internal/signal"
	"meshlink/internal/tun"
)

const (
	probeInterval = 2 * time.Second
	directTimeout = 30 * time.Second
	defaultMTU    = 1400
)

type peerState struct {
	info       signal.PeerInfo
	vip        net.IP
	vip6       net.IP
	routes     []*net.IPNet
	session    *secure.Session
	endpoint   *net.UDPAddr
	directAddr *net.UDPAddr
	lastDirect time.Time
	isRelay    bool
	rtt        time.Duration
	lastProbe  time.Time
}

// Client 是一个组网节点。
type Client struct {
	name    string
	servers []string
	tunName string
	isRelay bool

	networkName   string
	networkSecret string
	advertise     []string
	statusAddr    string

	startedAt   time.Time
	bytesUp     uint64
	bytesDown   uint64
	packetsUp   uint64
	packetsDown uint64

	kp        *secure.KeyPair
	selfID    uint64
	selfVIP   net.IP
	selfVIP6  net.IP
	sig       net.Conn
	sigEnc    *json.Encoder
	sigDec    *json.Decoder
	udp       *net.UDPConn
	serverUDP *net.UDPAddr
	tun       *tun.Device

	mu          sync.RWMutex
	peers       map[uint64]*peerState
	routesAdded map[string]bool
}

// Options 是客户端配置。
type Options struct {
	Name          string
	Servers       string
	TunName       string
	Relay         bool
	NetworkName   string
	NetworkSecret string
	Advertise     []string
	StatusAddr    string
}

// New 创建客户端。Servers 是逗号分隔的多个信令入口（可为域名）；
// Advertise 是本节点代理暴露的子网列表。
func New(opts Options) *Client {
	// 支持 EasyTier 风格的地址写法：tcp://host:port，多个地址用逗号或空格分隔。
	fields := strings.FieldsFunc(opts.Servers, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n'
	})
	sanitized := make([]string, 0, len(fields))
	for _, s := range fields {
		s = strings.TrimSpace(s)
		for _, prefix := range []string{"tcp://", "udp://", "ws://", "wss://", "quic://", "wg://"} {
			s = strings.TrimPrefix(s, prefix)
		}
		if s != "" {
			sanitized = append(sanitized, s)
		}
	}
	var adv []string
	for _, r := range opts.Advertise {
		r = strings.TrimSpace(r)
		if r != "" {
			if _, _, err := net.ParseCIDR(r); err == nil {
				adv = append(adv, r)
			}
		}
	}
	return &Client{
		name:          opts.Name,
		servers:       sanitized,
		tunName:       opts.TunName,
		isRelay:       opts.Relay,
		networkName:   opts.NetworkName,
		networkSecret: opts.NetworkSecret,
		advertise:     adv,
		statusAddr:    opts.StatusAddr,
		peers:         map[uint64]*peerState{},
		routesAdded:   map[string]bool{},
	}
}

// Run 启动节点并阻塞直到 ctx 取消或发生不可恢复错误。
func (c *Client) Run(ctx context.Context) error {
	kp, err := secure.GenerateKeyPair()
	if err != nil {
		return err
	}
	c.kp = kp

	if err := c.registerSession(); err != nil {
		return err
	}
	defer c.closeSignal()

	dev, err := tun.Open(c.tunName)
	if err != nil {
		return fmt.Errorf("创建 TUN: %w", err)
	}
	defer dev.Close()
	c.tun = dev
	if err := c.configureTun(); err != nil {
		return fmt.Errorf("配置 TUN: %w", err)
	}
	return c.serve(ctx, dev)
}

// TunProvider 由宿主（如 Android VpnService）实现，在拿到分配的虚拟地址后建立 TUN 并返回 fd。
// routes 是其他节点代理暴露的子网（逗号分隔的 CIDR），供平台预先加路由。
type TunProvider interface {
	Establish(vip4 string, vip6 string, routes string) int
}

// RunWithProvider 先注册取得虚拟地址，再交由宿主建立 VPN，接管其 tun fd 运行。
// 适用于系统代为配置网卡的平台（Android）。
func (c *Client) RunWithProvider(ctx context.Context, p TunProvider) error {
	kp, err := secure.GenerateKeyPair()
	if err != nil {
		return err
	}
	c.kp = kp

	if err := c.registerSession(); err != nil {
		return err
	}
	defer c.closeSignal()

	vip6 := ""
	if c.selfVIP6 != nil {
		vip6 = c.selfVIP6.String()
	}
	fd := p.Establish(c.selfVIP.String(), vip6, strings.Join(c.reachableRoutes(), ","))
	if fd < 0 {
		return errors.New("宿主未能建立 VPN")
	}
	dev, err := tun.FromFD(fd)
	if err != nil {
		return fmt.Errorf("接管 TUN: %w", err)
	}
	defer dev.Close()
	c.tun = dev
	return c.serve(ctx, dev)
}

// serve 启动数据面循环，阻塞到 ctx 取消。dev 已经由调用方打开并配置。
func (c *Client) serve(ctx context.Context, dev *tun.Device) error {
	udp, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil {
		return err
	}
	c.udp = udp
	defer udp.Close()

	log.Printf("节点 %q 已上线: id=%x vip=%s vip6=%s tun=%s", c.name, c.selfID, c.selfVIP, c.selfVIP6, dev.Name())

	c.startedAt = time.Now()
	if c.statusAddr != "" {
		go c.serveStatus(ctx)
	}

	go c.signalMaintain(ctx)
	go c.tunLoop()
	go c.udpLoop()
	go c.probeLoop(ctx)

	<-ctx.Done()
	c.removeTunRoutes()
	return nil
}

// dialServer 按配置顺序尝试各个入口，返回首个连接成功的控制连接。
func (c *Client) dialServer() (net.Conn, error) {
	if len(c.servers) == 0 {
		return nil, errors.New("未配置服务器地址")
	}
	var lastErr error
	for _, addr := range c.servers {
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err == nil {
			return conn, nil
		}
		lastErr = fmt.Errorf("%s: %w", addr, err)
	}
	return nil, lastErr
}

// registerSession 建立（或重建）控制连接并完成注册。
// 重连后服务器按节点名保持同一 ID 和虚拟地址。
func (c *Client) registerSession() error {
	conn, err := c.dialServer()
	if err != nil {
		return fmt.Errorf("连接信令服务器: %w", err)
	}
	enc := json.NewEncoder(conn)
	req := signal.Message{
		Type:    signal.TypeRegister,
		Network: c.networkName,
		Peer:    &signal.PeerInfo{Name: c.name, PubKey: c.kp.PublicBase64(), Relay: c.isRelay, Routes: c.advertise},
	}
	if c.networkName != "" && c.networkSecret != "" {
		req.Auth = auth.Proof(c.networkSecret, c.name, c.kp.PublicBase64())
	}
	if err := enc.Encode(req); err != nil {
		conn.Close()
		return err
	}
	dec := json.NewDecoder(conn)
	var resp signal.Message
	if err := dec.Decode(&resp); err != nil {
		conn.Close()
		return fmt.Errorf("注册响应: %w", err)
	}
	if resp.Type == signal.TypeError {
		conn.Close()
		return errors.New(resp.Error)
	}
	if resp.Type != signal.TypeRegisterOK || resp.Peer == nil {
		conn.Close()
		return fmt.Errorf("意外的注册响应: %s", resp.Type)
	}
	vip := net.ParseIP(resp.Peer.VIP).To4()
	if vip == nil {
		conn.Close()
		return errors.New("服务器未分配虚拟地址")
	}
	vip6 := net.ParseIP(resp.Peer.VIP6)
	udpAddr, err := net.ResolveUDPAddr("udp", conn.RemoteAddr().String())
	if err != nil {
		conn.Close()
		return err
	}

	c.mu.Lock()
	c.sig = conn
	c.sigEnc = enc
	c.sigDec = dec
	c.selfID = resp.Peer.ID
	c.selfVIP = vip
	c.selfVIP6 = vip6
	c.serverUDP = udpAddr
	c.mu.Unlock()

	// 重连后地址可能变化，重新下发地址；已存在的地址会被 iproute2 忽略。
	if c.tun != nil {
		if err := c.configureTun(); err != nil {
			log.Printf("重新配置 TUN 失败: %v", err)
		}
	}

	c.applyPeers(resp.Peers)
	return nil
}

// configureTun 用当前分配的 IPv4/IPv6 地址配置接口。
func (c *Client) configureTun() error {
	c.mu.RLock()
	v4 := c.selfVIP
	v6 := c.selfVIP6
	c.mu.RUnlock()
	v6s := ""
	if v6 != nil {
		v6s = v6.String()
	}
	return c.tun.Configure(v4.String(), v6s, defaultMTU)
}

func (c *Client) closeSignal() {
	c.mu.Lock()
	conn := c.sig
	c.sig = nil
	c.sigEnc = nil
	c.sigDec = nil
	c.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
}

// signalMaintain 持续读取推送消息，断线后自动切换入口重连并重新注册。
func (c *Client) signalMaintain(ctx context.Context) {
	backoff := time.Second
	for {
		err := c.readSignals()
		if ctx.Err() != nil {
			return
		}
		log.Printf("信令连接断开: %v，准备重连", err)
		c.closeSignal()

		reconnected := false
		for !reconnected {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if err := c.registerSession(); err != nil {
				log.Printf("重连失败: %v", err)
				if backoff < 8*time.Second {
					backoff *= 2
				}
				continue
			}
			c.mu.RLock()
			remote := ""
			if c.sig != nil {
				remote = c.sig.RemoteAddr().String()
			}
			c.mu.RUnlock()
			log.Printf("已重连信令服务器 %s", remote)
			backoff = time.Second
			reconnected = true
		}
	}
}

func (c *Client) readSignals() error {
	c.mu.RLock()
	dec := c.sigDec
	c.mu.RUnlock()
	if dec == nil {
		return errors.New("无信令连接")
	}
	for {
		var msg signal.Message
		if err := dec.Decode(&msg); err != nil {
			return err
		}
		if msg.Type == signal.TypePeers {
			c.applyPeers(msg.Peers)
		}
	}
}

// applyPeers 应用节点表，并在需要时为代理子网补加本地路由。
func (c *Client) applyPeers(list []signal.PeerInfo) {
	c.mu.Lock()
	seen := make(map[uint64]bool, len(list))
	for _, p := range list {
		if p.ID == c.selfID {
			continue
		}
		seen[p.ID] = true
		ps, ok := c.peers[p.ID]
		if !ok {
			ps = &peerState{}
			c.peers[p.ID] = ps
		}
		oldPub := ps.info.PubKey
		ps.info = p
		ps.isRelay = p.Relay
		ps.vip = net.ParseIP(p.VIP).To4()
		ps.vip6 = net.ParseIP(p.VIP6)
		ps.routes = ps.routes[:0]
		for _, cidr := range p.Routes {
			if _, n, err := net.ParseCIDR(cidr); err == nil {
				ps.routes = append(ps.routes, n)
			}
		}
		if p.Endpoint != "" {
			if a, err := net.ResolveUDPAddr("udp", p.Endpoint); err == nil {
				ps.endpoint = a
			}
		}
		if p.PubKey != "" && (p.PubKey != oldPub || ps.session == nil) {
			if pub, err := secure.ParsePublic(p.PubKey); err == nil {
				if sess, err := c.kp.Session(pub, c.selfID, p.ID); err == nil {
					ps.session = sess
					log.Printf("已与 %q 建立加密会话", p.Name)
				}
			}
		}
	}
	for id := range c.peers {
		if !seen[id] {
			delete(c.peers, id)
		}
	}
	c.mu.Unlock()

	c.syncTunRoutes()
}

// reachableRoutes 汇总其他节点代理暴露的子网，供宿主在建立 TUN 时预置路由。
func (c *Client) reachableRoutes() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	seen := map[string]bool{}
	var out []string
	for _, p := range c.peers {
		for _, cidr := range p.info.Routes {
			if !seen[cidr] {
				seen[cidr] = true
				out = append(out, cidr)
			}
		}
	}
	return out
}

// syncTunRoutes 把尚未加过路由的代理子网写入本地 TUN。
func (c *Client) syncTunRoutes() {
	if c.tun == nil {
		return
	}
	for _, cidr := range c.reachableRoutes() {
		c.mu.Lock()
		added := c.routesAdded[cidr]
		c.mu.Unlock()
		if added {
			continue
		}
		if err := c.tun.AddRoute(cidr); err != nil {
			log.Printf("添加子网路由 %s 失败: %v", cidr, err)
			continue
		}
		c.mu.Lock()
		c.routesAdded[cidr] = true
		c.mu.Unlock()
		log.Printf("已添加子网路由 %s", cidr)
	}
}

// removeTunRoutes 退出时清理本进程添加的子网路由。
func (c *Client) removeTunRoutes() {
	if c.tun == nil {
		return
	}
	c.mu.Lock()
	list := make([]string, 0, len(c.routesAdded))
	for cidr := range c.routesAdded {
		list = append(list, cidr)
	}
	c.routesAdded = map[string]bool{}
	c.mu.Unlock()

	for _, cidr := range list {
		if err := c.tun.RemoveRoute(cidr); err != nil {
			log.Printf("清理路由 %s 失败: %v", cidr, err)
		}
	}
}

// tunLoop 将虚拟网卡上的 IP 包加密发往对应节点。
func (c *Client) tunLoop() {
	buf := make([]byte, defaultMTU+64)
	for {
		n, err := c.tun.Read(buf)
		if err != nil {
			log.Printf("TUN 读取结束: %v", err)
			return
		}
		c.forwardPacket(buf[:n])
	}
}

func (c *Client) forwardPacket(pkt []byte) {
	if len(pkt) < 1 {
		return
	}
	var dstIP net.IP
	switch pkt[0] >> 4 {
	case 4:
		if len(pkt) < 20 {
			return
		}
		dstIP = net.IP(pkt[16:20])
	case 6:
		if len(pkt) < 40 {
			return
		}
		dstIP = net.IP(pkt[24:40])
	default:
		return
	}

	c.mu.RLock()
	var ps *peerState
	bestPrefix := -1
	for _, p := range c.peers {
		if (p.vip != nil && p.vip.Equal(dstIP)) || (p.vip6 != nil && p.vip6.Equal(dstIP)) {
			ps = p
			break
		}
		for _, n := range p.routes {
			if n.Contains(dstIP) {
				if ones, _ := n.Mask.Size(); ones > bestPrefix {
					bestPrefix = ones
					ps = p
				}
			}
		}
	}
	if ps == nil || ps.session == nil {
		c.mu.RUnlock()
		return
	}
	peerID := ps.info.ID
	sess := ps.session
	dstAddr := c.selectPath(ps)
	c.mu.RUnlock()

	var nonce [secure.NonceSize]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return
	}
	f := proto.Frame{Type: proto.TypeData, TTL: proto.MaxTTL, Src: c.selfID, Dst: peerID, Nonce: nonce, Payload: sess.Seal(nonce[:], pkt)}
	c.udp.WriteToUDP(f.Encode(), dstAddr)
	c.countUp(len(pkt))
}

// selectPath 按“直连 > 中继节点 > 服务器”的优先级选择下一跳。
// 调用方需持有读锁。
func (c *Client) selectPath(ps *peerState) *net.UDPAddr {
	if ps.directAddr != nil && time.Since(ps.lastDirect) < directTimeout {
		return ps.directAddr
	}
	var best *peerState
	for _, p := range c.peers {
		if p == ps || !p.isRelay || p.session == nil {
			continue
		}
		if p.directAddr == nil || time.Since(p.lastDirect) >= directTimeout {
			continue
		}
		if best == nil || p.rtt < best.rtt {
			best = p
		}
	}
	if best != nil {
		return best.directAddr
	}
	return c.serverUDP
}

// udpLoop 处理探测与数据帧。
func (c *Client) udpLoop() {
	buf := make([]byte, 2048)
	for {
		n, addr, err := c.udp.ReadFromUDP(buf)
		if err != nil {
			log.Printf("UDP 读取结束: %v", err)
			return
		}
		f, err := proto.Decode(buf[:n])
		if err != nil {
			continue
		}
		switch f.Type {
		case proto.TypeProbe:
			c.onProbe(f, addr)
		case proto.TypeData:
			c.onData(f)
		}
	}
}

func (c *Client) onProbe(f *proto.Frame, addr *net.UDPAddr) {
	if f.Src == 0 {
		return // 服务器 ack，仅用于让服务器记录我们的地址
	}
	c.mu.Lock()
	ps := c.peers[f.Src]
	if ps != nil && f.Dst == c.selfID {
		ps.directAddr = addr
		ps.lastDirect = time.Now()
		if len(f.Payload) == 1 && !ps.lastProbe.IsZero() {
			ps.rtt = time.Since(ps.lastProbe)
		}
	}
	c.mu.Unlock()
	if ps == nil {
		return
	}
	if len(f.Payload) == 0 {
		reply := (&proto.Frame{Type: proto.TypeProbe, Src: c.selfID, Dst: f.Src, Payload: []byte{1}}).Encode()
		c.udp.WriteToUDP(reply, addr)
	}
}

func (c *Client) onData(f *proto.Frame) {
	if f.Dst != c.selfID {
		c.relayFrame(f)
		return
	}
	c.mu.RLock()
	ps := c.peers[f.Src]
	c.mu.RUnlock()
	if ps == nil || ps.session == nil {
		return
	}
	pt, err := ps.session.Open(f.Nonce[:], f.Payload)
	if err != nil {
		return
	}
	if len(pt) < 1 || (pt[0]>>4 != 4 && pt[0]>>4 != 6) {
		return
	}
	c.tun.Write(pt)
	c.countDown(len(pt))
}

// relayFrame 以中继身份转发不属于本节点的帧，不触碰加密负载。
func (c *Client) relayFrame(f *proto.Frame) {
	if !c.isRelay || f.TTL <= 1 {
		return
	}
	c.mu.RLock()
	ps := c.peers[f.Dst]
	var dst *net.UDPAddr
	if ps != nil {
		if ps.directAddr != nil && time.Since(ps.lastDirect) < directTimeout {
			dst = ps.directAddr
		} else {
			dst = c.serverUDP
		}
	}
	c.mu.RUnlock()
	if dst == nil {
		return
	}
	f.TTL--
	c.udp.WriteToUDP(f.Encode(), dst)
}

// probeLoop 周期刷新服务器侧地址并向各节点发起打洞探测。
func (c *Client) probeLoop(ctx context.Context) {
	t := time.NewTicker(probeInterval)
	defer t.Stop()
	for {
		c.sendProbes()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (c *Client) sendProbes() {
	// 让服务器记录并刷新我们的公网地址。
	c.mu.RLock()
	hello := (&proto.Frame{Type: proto.TypeProbe, Src: c.selfID}).Encode()
	serverUDP := c.serverUDP
	c.mu.RUnlock()
	if serverUDP != nil {
		c.udp.WriteToUDP(hello, serverUDP)
	}

	c.mu.RLock()
	targets := make([]struct {
		id   uint64
		addr *net.UDPAddr
	}, 0, len(c.peers))
	for id, p := range c.peers {
		if p.endpoint != nil {
			targets = append(targets, struct {
				id   uint64
				addr *net.UDPAddr
			}{id, p.endpoint})
		}
	}
	c.mu.RUnlock()

	now := time.Now()
	for _, tgt := range targets {
		// 已建立直连则降频，仅保留每 10 秒一次保活。
		c.mu.Lock()
		ps := c.peers[tgt.id]
		alive := ps != nil && now.Sub(ps.lastDirect) < directTimeout
		if ps != nil {
			ps.lastProbe = now
		}
		c.mu.Unlock()
		if alive && now.Unix()%10 != 0 {
			continue
		}
		probe := (&proto.Frame{Type: proto.TypeProbe, Src: c.selfID, Dst: tgt.id}).Encode()
		c.udp.WriteToUDP(probe, tgt.addr)
	}
}
