package lobby

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

type fakeProvider struct {
	info  Info
	peers []PeerView
}

func (f fakeProvider) SelfInfo() Info        { return f.info }
func (f fakeProvider) PeerViews() []PeerView { return f.peers }

func TestChatHistory(t *testing.T) {
	c := NewChat(fakeProvider{}, 7802)
	c.Receive(Message{From: "a", Text: "hi", Time: 1})
	c.Send(Message{From: "me", Text: "yo", Time: 2})

	history := c.History()
	if len(history) != 2 {
		t.Fatalf("history len = %d, want 2", len(history))
	}
	if history[1].Text != "yo" {
		t.Fatalf("unexpected message: %+v", history[1])
	}
}

// TestChatFanout 验证消息会通过虚拟网段投递给其他成员。
func TestChatFanout(t *testing.T) {
	received := make(chan Message, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat/receive" {
			http.NotFound(w, r)
			return
		}
		var msg Message
		if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		received <- msg
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	host, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	provider := fakeProvider{peers: []PeerView{{Name: "peer", VIP: host}}}

	c := NewChat(provider, port)
	c.Send(Message{From: "me", Text: "hello", Time: time.Now().Unix()})

	select {
	case msg := <-received:
		if msg.Text != "hello" || msg.From != "me" {
			t.Fatalf("unexpected message: %+v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("成员未收到广播消息")
	}
}

func TestHandleFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	s := &Server{
		cfg:      Config{ShareDir: dir, ShareAddr: "10.42.0.2:7803"},
		provider: fakeProvider{},
		chat:     NewChat(fakeProvider{}, 7802),
	}
	req := httptest.NewRequest("GET", "/api/files?path=", nil)
	rec := httptest.NewRecorder()
	s.handleFiles(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var entries []fileEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if !entries[0].Dir || entries[0].Name != "sub" {
		t.Errorf("目录应排在前面: %+v", entries[0])
	}
	if entries[1].Name != "a.txt" || entries[1].Size != 5 {
		t.Errorf("文件信息错误: %+v", entries[1])
	}
	if entries[1].URL != "http://10.42.0.2:7803//a.txt" && entries[1].URL != "http://10.42.0.2:7803/a.txt" {
		t.Errorf("下载地址错误: %s", entries[1].URL)
	}
}

func TestPortOf(t *testing.T) {
	if got := portOf("10.42.0.2:7802", 1); got != 7802 {
		t.Errorf("portOf = %d", got)
	}
	if got := portOf("", 7803); got != 7803 {
		t.Errorf("portOf fallback = %d", got)
	}
}
