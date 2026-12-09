package secure

import (
	"bytes"
	"testing"
)

// TestSessionSymmetric 验证两端各自协商出的会话可以互相加解密。
func TestSessionSymmetric(t *testing.T) {
	a, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	pubA, err := ParsePublic(a.PublicBase64())
	if err != nil {
		t.Fatal(err)
	}
	pubB, err := ParsePublic(b.PublicBase64())
	if err != nil {
		t.Fatal(err)
	}
	sa, err := a.Session(pubB, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := b.Session(pubA, 20, 10)
	if err != nil {
		t.Fatal(err)
	}

	nonce := make([]byte, NonceSize)
	nonce[0] = 7
	plaintext := []byte("ip packet bytes")

	ct := sa.Seal(nonce, plaintext)
	got, err := sb.Open(nonce, ct)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("plaintext mismatch: %q", got)
	}

	// 错误的 nonce 必须解密失败。
	bad := append([]byte(nil), nonce...)
	bad[1] = 9
	if _, err := sb.Open(bad, ct); err == nil {
		t.Fatal("错误 nonce 应解密失败")
	}
}
