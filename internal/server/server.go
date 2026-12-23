// Package server 实现信令服务器：节点注册、虚拟地址分配、公网地址发现与 UDP 中继。
package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"net"
	"sync"
	"time"

	"meshlink/internal/auth"
	"meshlink/internal/proto"
	"meshlink/internal/signal"
)

const (
	vipPrefix        = "10.42.0."
	vip6Prefix       = "fd42::"
	peerPushInterval = 5 * time.Second
)

type peerEntry struct {
	info     signal.PeerInfo
	udp      *net.UDPAddr
	conn     net.Conn
	enc      *json.Encoder
	lastSeen time.Time
}

// Server 持有全部节点状态。
type Server struct {
	name          string
	networkName   string
	networkSecret string
	mu            sync.Mutex
	peers         map[uint64]*peerEntry
	usedVIP       map[byte]bool
	udp           *net.UDPConn
}

// New 创建服务器实例。networkName 非空时只接受同名网络的节点，
// networkSecret 非空时会校验节点上报的 HMAC 校验值。
func New(name, networkName, networkSecret string) *Server {
	return &Server{
		name:          name,
		networkName:   networkName,
		networkSecret: networkSecret,
		peers:         map[uint64]*peerEntry{},
		usedVIP:       map[byte]bool{},
	}
}

// Run 在 listen 地址上同时提供 TCP 信令与 UDP 数据面，阻塞至出错。
func (s *Server) Run(listen string) error {
	udpAddr, err := net.ResolveUDPAddr("udp", listen)
	if err != nil {
		return err
	}
	udp, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("listen udp %s: %w", listen, err)
	}
	s.udp = udp
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		udp.Close()
		return fmt.Errorf("listen tcp %s: %w", listen, err)
	}
	log.Printf("信令服务器 %q 监听 %s（TCP 控制 + UDP 数据/中继）", s.name, listen)

	go s.udpLoop()
	go s.pushLoop()
	return s.acceptLoop(ln)
}

func (s *Server) acceptLoop(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)
	var req signal.Message
	if err := dec.Decode(&req); err != nil {
		return
	}
	if req.Type != signal.TypeRegister || req.Peer == nil {
		enc.Encode(signal.Message{Type: signal.TypeError, Error: "需要先发送 register"})
		return
	}
	if s.networkName != "" && req.Network != s.networkName {
		enc.Encode(signal.Message{Type: signal.TypeError, Error: "网络名不匹配"})
		return
	}
	if s.networkName != "" && s.networkSecret != "" {
		if !auth.Verify(s.networkSecret, req.Peer.Name, req.Peer.PubKey, req.Auth) {
			enc.Encode(signal.Message{Type: signal.TypeError, Error: "网络密钥无效"})
			return
		}
	}
	name := req.Peer.Name
	if name == "" {
		enc.Encode(signal.Message{Type: signal.TypeError, Error: "节点名不能为空"})
		return
	}
	id := nodeID(name)

	s.mu.Lock()
	entry, exists := s.peers[id]
	if exists && entry.info.Name != name {
		s.mu.Unlock()
		enc.Encode(signal.Message{Type: signal.TypeError, Error: "节点 ID 冲突"})
		return
	}
	if !exists {
		entry = &peerEntry{}
		s.peers[id] = entry
	}
	entry.conn = conn
	entry.enc = enc
	entry.lastSeen = time.Now()
	v4, v6 := s.allocVIPLocked(id, entry)
	entry.info = signal.PeerInfo{
		ID:     id,
		Name:   name,
		VIP:    v4,
		VIP6:   v6,
		PubKey: req.Peer.PubKey,
		Relay:  req.Peer.Relay,
		Routes: req.Peer.Routes,
	}
	self := entry.info
	peers := s.snapshotLocked()
	s.mu.Unlock()

	log.Printf("节点注册: %s id=%x vip=%s vip6=%s", name, id, self.VIP, self.VIP6)
	if err := enc.Encode(signal.Message{Type: signal.TypeRegisterOK, Peer: &self, Peers: peers}); err != nil {
		return
	}
	s.broadcastPeers()

	// 连接存活期间忽略客户端后续输入（心跳走 UDP），断开后下线由重连替换。
	for {
		if _, err := dec.Token(); err != nil {
			return
		}
	}
}

// allocVIPLocked 为新节点分配 10.42.0.x 与 fd42::x。调用方持有锁。
func (s *Server) allocVIPLocked(id uint64, entry *peerEntry) (string, string) {
	if entry.info.VIP != "" {
		return entry.info.VIP, entry.info.VIP6
	}
	for i := 2; i < 255; i++ {
		if !s.usedVIP[byte(i)] {
			s.usedVIP[byte(i)] = true
			return fmt.Sprintf("%s%d", vipPrefix, i), fmt.Sprintf("%s%d", vip6Prefix, i)
		}
	}
	return "", ""
}

func (s *Server) snapshotLocked() []signal.PeerInfo {
	out := make([]signal.PeerInfo, 0, len(s.peers))
	for _, p := range s.peers {
		info := p.info
		if p.udp != nil {
			info.Endpoint = p.udp.String()
		}
		out = append(out, info)
	}
	return out
}

func (s *Server) broadcastPeers() {
	s.mu.Lock()
	peers := s.snapshotLocked()
	targets := make([]*peerEntry, 0, len(s.peers))
	for _, p := range s.peers {
		if p.enc != nil {
			targets = append(targets, p)
		}
	}
	s.mu.Unlock()
	msg := signal.Message{Type: signal.TypePeers, Peers: peers}
	for _, p := range targets {
		p.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		p.enc.Encode(msg)
	}
}

func (s *Server) pushLoop() {
	t := time.NewTicker(peerPushInterval)
	defer t.Stop()
	for range t.C {
		s.broadcastPeers()
	}
}

func (s *Server) udpLoop() {
	buf := make([]byte, 2048)
	for {
		n, addr, err := s.udp.ReadFromUDP(buf)
		if err != nil {
			log.Printf("udp 读取失败: %v", err)
			return
		}
		f, err := proto.Decode(buf[:n])
		if err != nil {
			continue
		}
		if f.Dst == 0 {
			s.onHello(f, addr)
			continue
		}
		s.onRelay(buf[:n], f)
	}
}

// onHello 记录客户端公网地址；变化时立即推送新端点。
func (s *Server) onHello(f *proto.Frame, addr *net.UDPAddr) {
	s.mu.Lock()
	p := s.peers[f.Src]
	changed := false
	if p != nil {
		p.lastSeen = time.Now()
		if p.udp == nil || p.udp.String() != addr.String() {
			p.udp = addr
			changed = true
		}
	}
	s.mu.Unlock()
	ack := (&proto.Frame{Type: proto.TypeProbe, Src: 0, Dst: f.Src}).Encode()
	s.udp.WriteToUDP(ack, addr)
	if changed {
		s.broadcastPeers()
	}
}

// onRelay 按目的节点转发原始帧。
func (s *Server) onRelay(raw []byte, f *proto.Frame) {
	s.mu.Lock()
	dst := s.peers[f.Dst]
	var ip *net.UDPAddr
	if dst != nil {
		ip = dst.udp
	}
	s.mu.Unlock()
	if ip == nil {
		return
	}
	if _, err := s.udp.WriteToUDP(raw, ip); err != nil && !errors.Is(err, net.ErrClosed) {
		log.Printf("中继失败: %v", err)
	}
}

func nodeID(name string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	id := h.Sum64()
	if id == 0 {
		id = 1
	}
	return id
}
