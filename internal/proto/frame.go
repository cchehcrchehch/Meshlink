// Package proto 定义节点之间、节点与服务器之间的 UDP 帧格式。
// 所有帧共用一个固定头，服务器中继时无需理解负载。
package proto

import (
	"encoding/binary"
	"errors"
)

const (
	// TypeProbe 用于 NAT 打洞探测和心跳，负载可为空或单字节 1 表示应答。
	TypeProbe byte = 0
	// TypeData 携带加密后的 IP 包。
	TypeData byte = 1
)

const (
	nodeIDLen = 8
	nonceLen  = 12
	// HeaderLen = 类型 1 + TTL 1 + 源节点 8 + 目的节点 8 + nonce 12。
	HeaderLen = 1 + 1 + nodeIDLen + nodeIDLen + nonceLen

	// MaxTTL 是数据帧的生命周期初始值，限制最多经过的中继跳数。
	MaxTTL = 4
)

// Frame 是 UDP 传输单元。中继节点只读 Src/Dst/TTL，不触碰加密负载。
type Frame struct {
	Type    byte
	TTL     byte
	Src     uint64
	Dst     uint64
	Nonce   [nonceLen]byte
	Payload []byte
}

// Encode 序列化为线格式。
func (f *Frame) Encode() []byte {
	buf := make([]byte, HeaderLen+len(f.Payload))
	buf[0] = f.Type
	buf[1] = f.TTL
	binary.BigEndian.PutUint64(buf[2:10], f.Src)
	binary.BigEndian.PutUint64(buf[10:18], f.Dst)
	copy(buf[18:18+nonceLen], f.Nonce[:])
	copy(buf[HeaderLen:], f.Payload)
	return buf
}

// ErrShortFrame 表示缓冲区不足以容纳帧头。
var ErrShortFrame = errors.New("proto: short frame")

// Decode 从线格式解析。Payload 拷贝出独立切片。
func Decode(buf []byte) (*Frame, error) {
	if len(buf) < HeaderLen {
		return nil, ErrShortFrame
	}
	f := &Frame{Type: buf[0], TTL: buf[1]}
	f.Src = binary.BigEndian.Uint64(buf[2:10])
	f.Dst = binary.BigEndian.Uint64(buf[10:18])
	copy(f.Nonce[:], buf[18:18+nonceLen])
	if len(buf) > HeaderLen {
		f.Payload = append([]byte(nil), buf[HeaderLen:]...)
	}
	return f, nil
}
