package server

import (
	"os"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

// AdminNode 是管理界面展示的设备（节点）信息。
type AdminNode struct {
	ID        string   `json:"id"`
	FnvID     uint64   `json:"fnvId"`
	Name      string   `json:"name"`
	VIP       string   `json:"vip"`
	VIP6      string   `json:"vip6"`
	Relay     bool     `json:"relay"`
	Routes    []string `json:"routes"`
	Endpoint  string   `json:"endpoint"`
	Remote    string   `json:"remote"`
	Online    bool     `json:"online"`
	LastSeen  string   `json:"lastSeen"`
	LastSeenT int64    `json:"lastSeenTs"`
}

type AdminNetwork struct {
	Name   string `json:"name"`
	Nodes  int    `json:"nodes"`
	Online int    `json:"online"`
}

type adminState struct {
	server   *Server
	user     string
	pass     string
	session  string
	setupKey string
	needInit bool
	started  time.Time
}

func (s *Server) snapshotAdmin() ([]AdminNode, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	out := make([]AdminNode, 0, len(s.peers))
	online := 0
	for _, p := range s.peers {
		ep := ""
		if p.udp != nil {
			ep = p.udp.String()
		}
		onlineNode := p.conn != nil && !p.lastSeen.IsZero() && now.Sub(p.lastSeen) < 90*time.Second
		if onlineNode {
			online++
		}
		remote := ""
		if p.conn != nil {
			remote = p.conn.RemoteAddr().String()
		}
		out = append(out, AdminNode{
			ID:        fmtID(p.info.ID),
			FnvID:     p.info.ID,
			Name:      p.info.Name,
			VIP:       p.info.VIP,
			VIP6:      p.info.VIP6,
			Relay:     p.info.Relay,
			Routes:    p.info.Routes,
			Endpoint:  ep,
			Remote:    remote,
			Online:    onlineNode,
			LastSeen:  formatUnix(p.lastSeen),
			LastSeenT: p.lastSeen.Unix(),
		})
	}
	return out, online
}

func fmtID(id uint64) string {
	const hex = "0123456789abcdef"
	if id == 0 {
		return "0"
	}
	var b [16]byte
	for i := 15; i >= 0; i-- {
		b[i] = hex[id&0xf]
		id >>= 4
	}
	return strings.TrimLeft(string(b[:]), "0")
}

func formatUnix(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02 15:04:05")
}

// KickNode 断开并移除指定节点，释放其虚拟 IP。
func (s *Server) KickNode(fnvID uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.peers[fnvID]
	if !ok {
		return false
	}
	if p.conn != nil {
		p.conn.Close()
	}
	if p.info.VIP != "" {
		var idx int
		if _, err := fmtSscanf(p.info.VIP, &idx); err == nil && idx >= 0 && idx < 256 {
			s.usedVIP[byte(idx)] = false
		}
	}
	delete(s.peers, fnvID)
	return true
}

func fmtSscanf(vip string, out *int) (int, error) {
	var n int
	_, err := fmtSscanfImpl(vip, &n)
	*out = n
	return 1, err
}

func fmtSscanfImpl(vip string, out *int) (int, error) {
	prefix := "10.42.0."
	if !strings.HasPrefix(vip, prefix) {
		return 0, errBadVIP
	}
	n := 0
	for _, c := range vip[len(prefix):] {
		if c < '0' || c > '9' {
			return 0, errBadVIP
		}
		n = n*10 + int(c-'0')
	}
	*out = n
	return 1, nil
}

var errBadVIP = &vipError{}

type vipError struct{}

func (e *vipError) Error() string { return "bad vip" }

// RunAdmin 启动外部 Web 管理界面（默认 :7801），使用管理员用户名/密码登录。
func (s *Server) RunAdmin(addr, user, pass, setupKey string) error {
	if user == "" {
		user = "admin"
	}
	needInit := false
	if b, err := os.ReadFile("/etc/meshlink/admin.json"); err == nil {
		var acc struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if json.Unmarshal(b, &acc) == nil && acc.Username != "" && acc.Password != "" {
			user = acc.Username
			pass = acc.Password
			setupKey = ""
		}
	}
	if setupKey != "" {
		needInit = true
		pass = ""
	}
	sum := sha256.Sum256([]byte(user + ":" + pass))
	st := &adminState{server: s, user: user, pass: pass, session: hex.EncodeToString(sum[:]), setupKey: setupKey, needInit: needInit, started: time.Now()}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(adminHTML))
	})
	auth := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if st.pass != "" {
				got := r.Header.Get("X-Admin-Session")
				if got == "" {
					c, err := r.Cookie("ml_admin_token")
					if err == nil {
						got = c.Value
					}
				}
				if got != st.session {
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusUnauthorized)
					json.NewEncoder(w).Encode(map[string]any{"error": "未授权：需要管理令牌"})
					return
				}
			}
			h(w, r)
		}
	}
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/api/setup-status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"needSetup": st.needInit})
	})
	mux.HandleFunc("/api/setup", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, map[string]any{"error": "method not allowed"})
			return
		}
		if !st.needInit {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"error": "已完成初始化，无需重复设置"})
			return
		}
		var body struct {
			Key      string `json:"key"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"error": "invalid json"})
			return
		}
		if body.Key != st.setupKey {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, map[string]any{"error": "一次性登录密钥错误"})
			return
		}
		if strings.TrimSpace(body.Username) == "" || len(body.Password) < 6 {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"error": "用户名不能为空，密码至少 6 位"})
			return
		}
		user := strings.TrimSpace(body.Username)
		pass := body.Password
		_ = os.MkdirAll("/etc/meshlink", 0o755)
		accData, _ := json.MarshalIndent(map[string]string{"username": user, "password": pass}, "", "  ")
		if err := os.WriteFile("/etc/meshlink/admin.json", accData, 0o600); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			writeJSON(w, map[string]any{"error": "保存管理员账号失败"})
			return
		}
		sum := sha256.Sum256([]byte(user + ":" + pass))
		st.user, st.pass, st.session = user, pass, hex.EncodeToString(sum[:])
		st.setupKey = ""
		st.needInit = false
		_ = os.Remove("/etc/meshlink/setup-key")
		http.SetCookie(w, &http.Cookie{Name: "ml_admin_token", Value: st.session, Path: "/", MaxAge: 7 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		writeJSON(w, map[string]any{"ok": true, "username": user})
	})
	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, map[string]any{"error": "method not allowed"})
			return
		}
		if st.needInit {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, map[string]any{"error": "请先使用一次性登录密钥完成初始化"})
			return
		}
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Remember bool   `json:"remember"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if st.pass != "" && (body.Username != st.user || body.Password != st.pass) {
			w.WriteHeader(http.StatusUnauthorized)
			writeJSON(w, map[string]any{"error": "用户名或密码错误"})
			return
		}
		maxAge := 0
		if body.Remember {
			maxAge = 30 * 24 * 3600
		}
		http.SetCookie(w, &http.Cookie{Name: "ml_admin_token", Value: st.session, Path: "/", MaxAge: maxAge, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/status", auth(func(w http.ResponseWriter, r *http.Request) {
		nodes, online := s.snapshotAdmin()
		writeJSON(w, map[string]any{
			"name":        s.name,
			"network":     s.networkName,
			"nodes":       len(nodes),
			"online":      online,
			"uptimeSec":   int(time.Since(st.started).Seconds()),
			"authEnabled": st.pass != "",
		})
	}))
	mux.HandleFunc("/api/networks", auth(func(w http.ResponseWriter, r *http.Request) {
		nodes, online := s.snapshotAdmin()
		name := s.networkName
		if name == "" {
			name = "开放网络"
		}
		writeJSON(w, map[string]any{"items": []AdminNetwork{{Name: name, Nodes: len(nodes), Online: online}}})
	}))
	mux.HandleFunc("/api/nodes", auth(func(w http.ResponseWriter, r *http.Request) {
		nodes, _ := s.snapshotAdmin()
		writeJSON(w, map[string]any{"items": nodes})
	}))
	mux.HandleFunc("/api/account/update", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, map[string]any{"error": "method not allowed"})
			return
		}
		var body struct {
			OldPassword string `json:"old_password"`
			NewUsername string `json:"new_username"`
			NewPassword string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"error": "invalid json"})
			return
		}
		if st.pass != "" && body.OldPassword != st.pass {
			w.WriteHeader(http.StatusForbidden)
			writeJSON(w, map[string]any{"error": "当前密码错误"})
			return
		}
		newUser := st.user
		newPass := st.pass
		if strings.TrimSpace(body.NewUsername) != "" {
			newUser = strings.TrimSpace(body.NewUsername)
		}
		if body.NewPassword != "" {
			if len(body.NewPassword) < 6 {
				w.WriteHeader(http.StatusBadRequest)
				writeJSON(w, map[string]any{"error": "新密码长度不能少于 6 位"})
				return
			}
			newPass = body.NewPassword
		}
		sum := sha256.Sum256([]byte(newUser + ":" + newPass))
		st.user = newUser
		st.pass = newPass
		st.session = hex.EncodeToString(sum[:])
		_ = os.MkdirAll("/etc/meshlink", 0o755)
		accData, _ := json.MarshalIndent(map[string]string{"username": newUser, "password": newPass}, "", "  ")
		if err := os.WriteFile("/etc/meshlink/admin.json", accData, 0o600); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			writeJSON(w, map[string]any{"error": "保存管理员账号失败"})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "ml_admin_token", Value: st.session, Path: "/", MaxAge: 7 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		writeJSON(w, map[string]any{"ok": true, "username": newUser})
	}))
	mux.HandleFunc("/api/nodes/kick", auth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, map[string]any{"error": "method not allowed"})
			return
		}
		var body struct{ ID uint64 `json:"id"` }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			writeJSON(w, map[string]any{"error": "invalid json"})
			return
		}
		ok := s.KickNode(body.ID)
		writeJSON(w, map[string]any{"ok": ok})
	}))
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

var _ = sync.Mutex{}
