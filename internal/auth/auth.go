// Package auth 提供网络共享密钥的校验值计算，避免密钥明文出现在控制通道。
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

// Proof 计算 HMAC-SHA256(secret, name + "\n" + pubkey) 的十六进制串。
// 使用固定的拼接顺序，服务端与客户端必须一致。
func Proof(secret, name, pubKey string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(name))
	mac.Write([]byte("\n"))
	mac.Write([]byte(pubKey))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify 以常量时间比较校验值。
func Verify(secret, name, pubKey, provided string) bool {
	return hmac.Equal([]byte(Proof(secret, name, pubKey)), []byte(provided))
}
