// Package signal 定义控制平面的消息类型，使用换行分隔的 JSON 传输。
package signal

// 消息类型。
const (
	TypeRegister   = "register"
	TypeRegisterOK = "register_ok"
	TypePeers      = "peers"
	TypeError      = "error"
)

// PeerInfo 是一个节点的对外视图。Endpoint 是服务器观测到的公网 UDP 地址。
type PeerInfo struct {
	ID       uint64 `json:"id"`
	Name     string `json:"name"`
	VIP      string `json:"vip"`
	VIP6     string `json:"vip6,omitempty"`
	PubKey   string `json:"pubkey"`
	Endpoint string `json:"endpoint,omitempty"`
	Relay    bool   `json:"relay,omitempty"`
}

// Message 是控制平面的统一消息体。
type Message struct {
	Type  string     `json:"type"`
	Peer  *PeerInfo  `json:"peer,omitempty"`
	Peers []PeerInfo `json:"peers,omitempty"`
	Error string     `json:"error,omitempty"`
}
