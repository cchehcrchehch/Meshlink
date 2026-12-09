package server

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"meshlink/internal/auth"
	"meshlink/internal/signal"
)

func register(t *testing.T, s *Server, req signal.Message) signal.Message {
	t.Helper()
	serverSide, clientSide := net.Pipe()
	t.Cleanup(func() { clientSide.Close() })
	go s.handleConn(serverSide)

	enc := json.NewEncoder(clientSide)
	dec := json.NewDecoder(clientSide)
	if err := enc.Encode(req); err != nil {
		t.Fatalf("encode register: %v", err)
	}
	clientSide.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp signal.Message
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return resp
}

// TestRegisterAssignsDualStackVIP 验证注册流程同时分配 IPv4 与 IPv6 虚拟地址，
// 并保留中继标记与代理子网。
func TestRegisterAssignsDualStackVIP(t *testing.T) {
	s := New("test", "", "")
	resp := register(t, s, signal.Message{
		Type: signal.TypeRegister,
		Peer: &signal.PeerInfo{Name: "alpha", PubKey: "AAAA", Relay: true, Routes: []string{"192.168.1.0/24"}},
	})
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
	if len(resp.Peer.Routes) != 1 || resp.Peer.Routes[0] != "192.168.1.0/24" {
		t.Errorf("routes = %v", resp.Peer.Routes)
	}
}

// TestRegisterRequiresNetworkSecret 验证启用了网络密钥的服务器会拒绝错误校验值。
func TestRegisterRequiresNetworkSecret(t *testing.T) {
	s := New("test", "home", "s3cret")
	pub := "PUBKEY"

	req := signal.Message{
		Type:    signal.TypeRegister,
		Network: "home",
		Auth:    auth.Proof("wrong", "alpha", pub),
		Peer:    &signal.PeerInfo{Name: "alpha", PubKey: pub},
	}
	if resp := register(t, s, req); resp.Type != signal.TypeError {
		t.Fatalf("错误密钥应被拒绝, got %+v", resp)
	}

	req.Auth = auth.Proof("s3cret", "alpha", pub)
	if resp := register(t, s, req); resp.Type != signal.TypeRegisterOK {
		t.Fatalf("正确密钥应通过, got %+v", resp)
	}
}

// TestRegisterRejectsWrongNetwork 验证网络名不匹配时拒绝注册。
func TestRegisterRejectsWrongNetwork(t *testing.T) {
	s := New("test", "home", "s3cret")
	req := signal.Message{
		Type:    signal.TypeRegister,
		Network: "other",
		Auth:    auth.Proof("s3cret", "alpha", "PUBKEY"),
		Peer:    &signal.PeerInfo{Name: "alpha", PubKey: "PUBKEY"},
	}
	if resp := register(t, s, req); resp.Type != signal.TypeError {
		t.Fatalf("错误网络名应被拒绝, got %+v", resp)
	}
}
