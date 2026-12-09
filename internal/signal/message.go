// Package signal 定义控制平面的消息类型，使用换行分隔的 JSON 传输。
package signal

// 消息类型。
const (
	TypeRegister   = "register"
	TypeRegisterOK = "register_ok"
	TypePeers      = "peers"
	TypeError      = "error"
)

// PeerInfo 是一个节点的对外视图。Endpoint 是服务器观测到的公网 UDP 地址，
// Routes 是该节点代理暴露的子网（CIDR）。
type PeerInfo struct {
	ID       uint64   `json:"id"`
	Name     string   `json:"name"`
	VIP      string   `json:"vip"`
	VIP6     string   `json:"vip6,omitempty"`
	PubKey   string   `json:"pubkey"`
	Endpoint string   `json:"endpoint,omitempty"`
	Relay    bool     `json:"relay,omitempty"`
	Routes   []string `json:"routes,omitempty"`
}

// Message 是控制平面的统一消息体。
// Network 与 Auth 仅出现在 register 消息中：Auth 为
// HMAC-SHA256(networkSecret, name + "\n" + pubkey) 的十六进制串。
type Message struct {
	Type    string     `json:"type"`
	Network string     `json:"network,omitempty"`
	Auth    string     `json:"auth,omitempty"`
	Peer    *PeerInfo  `json:"peer,omitempty"`
	Peers   []PeerInfo `json:"peers,omitempty"`
	Error   string     `json:"error,omitempty"`
}
