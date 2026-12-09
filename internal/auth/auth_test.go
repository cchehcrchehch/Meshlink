package auth

import "testing"

func TestProofDeterministicAndVerify(t *testing.T) {
	a := Proof("secret", "node", "PUB")
	b := Proof("secret", "node", "PUB")
	if a != b {
		t.Fatal("同样输入应得到同样校验值")
	}
	if !Verify("secret", "node", "PUB", a) {
		t.Fatal("正确校验值应通过")
	}
	if Verify("other", "node", "PUB", a) {
		t.Fatal("错误密钥不应通过")
	}
	if Verify("secret", "node2", "PUB", a) {
		t.Fatal("错误节点名不应通过")
	}
}
