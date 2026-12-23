package profile

import (
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	p := &Profile{
		Name:          "node-a",
		Servers:       "tcp://example.com:7000,backup.example.com",
		Relay:         true,
		NetworkName:   "home",
		NetworkSecret: "secret",
		Advertise:     []string{"10.0.0.0/24", " "},
	}
	data, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != CurrentVersion || got.Name != "node-a" || !got.Relay {
		t.Fatalf("解析结果不正确：%+v", got)
	}
	if len(got.Advertise) != 1 || got.Advertise[0] != "10.0.0.0/24" {
		t.Fatalf("advertise 未清理：%v", got.Advertise)
	}
}

func TestValidateRequiresName(t *testing.T) {
	if _, err := Parse([]byte(`{"servers":"example.com"}`)); err == nil {
		t.Fatal("缺少节点名时应报错")
	}
	if _, err := Parse([]byte(`{"name":"` + strings.Repeat("a", 65) + `"}`)); err == nil {
		t.Fatal("超长节点名应报错")
	}
}

func TestVersionDefault(t *testing.T) {
	p, err := Parse([]byte(`{"name":"node"}`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != CurrentVersion {
		t.Fatalf("版本应补全为 %d，实际 %d", CurrentVersion, p.Version)
	}
}
