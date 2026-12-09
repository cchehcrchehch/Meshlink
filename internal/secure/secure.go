// Package secure 提供基于 X25519 的会话密钥协商与 AES-256-GCM 加解密。
package secure

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
)

// KeyPair 是节点的长期 X25519 密钥对。
type KeyPair struct {
	priv *ecdh.PrivateKey
}

// GenerateKeyPair 生成临时密钥对。
func GenerateKeyPair() (*KeyPair, error) {
	p, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &KeyPair{priv: p}, nil
}

// PublicBase64 返回用于信令交换的 Base64 公钥。
func (k *KeyPair) PublicBase64() string {
	return base64.StdEncoding.EncodeToString(k.priv.PublicKey().Bytes())
}

// ParsePublic 解析对端公钥。
func ParsePublic(s string) (*ecdh.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("decode pubkey: %w", err)
	}
	return ecdh.X25519().NewPublicKey(b)
}

// Session 封装与单个对端的 GCM 加密器。
type Session struct {
	aead cipher.AEAD
}

// Session 与对端协商会话密钥。双方以相同顺序拼接节点 ID，
// 保证两端派生出相同的密钥。
func (k *KeyPair) Session(peerPub *ecdh.PublicKey, selfID, peerID uint64) (*Session, error) {
	shared, err := k.priv.ECDH(peerPub)
	if err != nil {
		return nil, fmt.Errorf("ecdh: %w", err)
	}
	lo, hi := selfID, peerID
	if lo > hi {
		lo, hi = hi, lo
	}
	h := sha256.New()
	var idbuf [16]byte
	binary.BigEndian.PutUint64(idbuf[0:8], lo)
	binary.BigEndian.PutUint64(idbuf[8:16], hi)
	h.Write(shared)
	h.Write(idbuf[:])
	block, err := aes.NewCipher(h.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Session{aead: aead}, nil
}

// Seal 加密明文。
func (s *Session) Seal(nonce, plaintext []byte) []byte {
	return s.aead.Seal(nil, nonce, plaintext, nil)
}

// Open 解密。
func (s *Session) Open(nonce, ciphertext []byte) ([]byte, error) {
	return s.aead.Open(nil, nonce, ciphertext, nil)
}

// NonceSize 返回 GCM nonce 长度，调用方应使用随机 nonce。
const NonceSize = 12
