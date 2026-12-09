// Package lobby 提供类似 MCTier 的大厅能力：本地 Web 控制台、成员视图、
// 基于虚拟网段的 P2P 聊天室与文件共享。
package lobby

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

//go:embed ui.html
var uiFS embed.FS

// Info 描述本节点。
type Info struct {
	Name string `json:"name"`
	VIP  string `json:"vip"`
	VIP6 string `json:"vip6"`
	Tun  string `json:"tun"`
}

// PeerView 是控制台展示的成员信息。
type PeerView struct {
	Name      string   `json:"name"`
	VIP       string   `json:"vip"`
	VIP6      string   `json:"vip6,omitempty"`
	Path      string   `json:"path"`
	RTTMillis int64    `json:"rtt_ms"`
	Routes    []string `json:"routes,omitempty"`
}

// Provider 由节点实现，向大厅暴露自身与成员信息。
type Provider interface {
	SelfInfo() Info
	PeerViews() []PeerView
}

// Config 是各服务的监听配置。空地址表示不启用。
type Config struct {
	UIAddr    string // 本地控制台，例如 127.0.0.1:7801
	ChatAddr  string // 聊天室，例如 10.42.0.2:7802
	ShareAddr string // 文件共享，例如 10.42.0.2:7803
	ShareDir  string // 共享目录
}

// Message 是一条聊天消息。
type Message struct {
	From string `json:"from"`
	Text string `json:"text"`
	Time int64  `json:"time"`
}

// Chat 维护消息历史并负责向成员广播。
type Chat struct {
	mu       sync.Mutex
	messages []Message
	provider Provider
	client   *http.Client
	port     int
}

// NewChat 创建聊天室。port 是成员侧接收端口。
func NewChat(provider Provider, port int) *Chat {
	return &Chat{
		provider: provider,
		client:   &http.Client{Timeout: 3 * time.Second},
		port:     port,
	}
}

// Send 记录消息并异步广播给所有成员。
func (c *Chat) Send(msg Message) {
	c.append(msg)
	go c.fanout(msg)
}

// Receive 接收来自其他成员的消息。
func (c *Chat) Receive(msg Message) {
	c.append(msg)
}

func (c *Chat) append(msg Message) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messages = append(c.messages, msg)
	if len(c.messages) > 500 {
		c.messages = c.messages[len(c.messages)-500:]
	}
}

// History 返回最近的消息副本。
func (c *Chat) History() []Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Message, len(c.messages))
	copy(out, c.messages)
	return out
}

func (c *Chat) fanout(msg Message) {
	body, err := json.Marshal(msg)
	if err != nil {
		return
	}
	for _, p := range c.provider.PeerViews() {
		if p.VIP == "" {
			continue
		}
		url := fmt.Sprintf("http://%s:%d/api/chat/receive", p.VIP, c.port)
		resp, err := c.client.Post(url, "application/json", bytes.NewReader(body))
		if err != nil {
			continue
		}
		resp.Body.Close()
	}
}

// Server 聚合控制台、聊天与文件共享服务。
type Server struct {
	cfg      Config
	provider Provider
	chat     *Chat
}

// Start 启动各服务，ctx 取消时关闭。
func Start(ctx context.Context, provider Provider, cfg Config) {
	s := &Server{cfg: cfg, provider: provider, chat: NewChat(provider, portOf(cfg.ChatAddr, 7802))}
	if cfg.UIAddr != "" {
		go s.serveUI(ctx)
	}
	if cfg.ChatAddr != "" {
		go s.serveChat(ctx)
	}
	if cfg.ShareDir != "" && cfg.ShareAddr != "" {
		go s.serveShare(ctx)
	}
}

func portOf(addr string, fallback int) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fallback
	}
	var p int
	fmt.Sscanf(port, "%d", &p)
	if p == 0 {
		return fallback
	}
	return p
}

func (s *Server) serveUI(ctx context.Context) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/chat", s.handleChatHistory)
	mux.HandleFunc("/api/chat/send", s.handleChatSend)
	mux.HandleFunc("/api/files", s.handleFiles)
	s.serve(ctx, s.cfg.UIAddr, mux, "控制台")
}

func (s *Server) serveChat(ctx context.Context) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/chat", s.handleChatHistory)
	mux.HandleFunc("/api/chat/send", s.handleChatSend)
	mux.HandleFunc("/api/chat/receive", s.handleChatReceive)
	s.serve(ctx, s.cfg.ChatAddr, mux, "聊天室")
}

func (s *Server) serveShare(ctx context.Context) {
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(s.cfg.ShareDir)))
	s.serve(ctx, s.cfg.ShareAddr, mux, "文件共享")
}

func (s *Server) serve(ctx context.Context, addr string, handler http.Handler, name string) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Printf("%s 监听 %s 失败: %v", name, addr, err)
		return
	}
	srv := &http.Server{Handler: handler}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	log.Printf("%s 已启动: http://%s", name, addr)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Printf("%s 退出: %v", name, err)
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	data, err := uiFS.ReadFile("ui.html")
	if err != nil {
		http.Error(w, "界面缺失", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"self":  s.provider.SelfInfo(),
		"peers": s.provider.PeerViews(),
	})
}

func (s *Server) handleChatHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.chat.History())
}

func (s *Server) handleChatSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		From string `json:"from"`
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Text == "" {
		http.Error(w, "无效消息", http.StatusBadRequest)
		return
	}
	s.chat.Send(Message{From: req.From, Text: req.Text, Time: time.Now().Unix()})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleChatReceive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var msg Message
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil || msg.Text == "" {
		http.Error(w, "无效消息", http.StatusBadRequest)
		return
	}
	s.chat.Receive(msg)
	w.WriteHeader(http.StatusNoContent)
}

type fileEntry struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Dir  bool   `json:"dir"`
	URL  string `json:"url"`
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if s.cfg.ShareDir == "" {
		writeJSON(w, []fileEntry{})
		return
	}
	rel := r.URL.Query().Get("path")
	clean := filepath.Clean("/" + rel)
	full := filepath.Join(s.cfg.ShareDir, clean)
	entries, err := os.ReadDir(full)
	if err != nil {
		http.Error(w, "无法读取目录", http.StatusBadRequest)
		return
	}
	out := make([]fileEntry, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		url := "http://" + s.cfg.ShareAddr + "/" + filepath.Join(clean, e.Name())
		out = append(out, fileEntry{Name: e.Name(), Size: info.Size(), Dir: e.IsDir(), URL: url})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return out[i].Name < out[j].Name
	})
	writeJSON(w, out)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}
