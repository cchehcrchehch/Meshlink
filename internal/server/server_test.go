package server

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"meshlink/internal/signal"
)

// TestRegisterAssignsDualStackVIP 验证注册流程同时分配 IPv4 与 IPv6 虚拟地址，
// 并通过 TCP 控制通道返回节点表。
func TestRegisterAssignsDualStackVIP(t *testing.T) {
	s := New("test")
	serverSide, clientSide := net.Pipe()
	defer clientSide.Close()
	go s.handleConn(serverSide)

	enc := json.NewEncoder(clientSide)
	dec := json.NewDecoder(clientSide)
	req := signal.Message{Type: signal.TypeRegister, Peer: &signal.PeerInfo{Name: "alpha", PubKey: "AAAA", Relay: true}}
	if err := enc.Encode(req); err != nil {
		t.Fatalf("encode register: %v", err)
	}

	clientSide.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp signal.Message
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("decode register_ok: %v", err)
	}
	if resp.Type != signal.TypeRegisterOK || resp.Peer == nil {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Peer.VIP != "10.42.0.2" {
		t.Errorf("IPv4 VIP = %q, want 10.42.0.2", resp.Peer.VIP)
	}
	if resp.Peer.VIP6 != "fd42::2" {
		t.Errorf("IPv6 VIP = %q, want fd42::2", resp.Peer.VIP6)
	}
	if !resp.Peer.Relay {
		t.Error("relay 标记未保留")
	}
}
