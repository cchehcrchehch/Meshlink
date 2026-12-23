// Package profile 定义 Meshlink 的节点配置档案（.mlk），用于导入、导出与分享。
package profile

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CurrentVersion 是档案格式版本。
const CurrentVersion = 1

// Profile 是一份可分享的节点配置。
type Profile struct {
	Version       int      `json:"version"`
	Name          string   `json:"name"`
	Servers       string   `json:"servers"`
	Relay         bool     `json:"relay"`
	NetworkName   string   `json:"network_name"`
	NetworkSecret string   `json:"network_secret"`
	Advertise     []string `json:"advertise,omitempty"`
}

// Parse 解析档案并补全版本、做基础校验。
func Parse(data []byte) (*Profile, error) {
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("配置解析失败：%w", err)
	}
	if p.Version == 0 {
		p.Version = CurrentVersion
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// Marshal 序列化为带缩进的 JSON。
func (p *Profile) Marshal() ([]byte, error) {
	if p.Version == 0 {
		p.Version = CurrentVersion
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return json.MarshalIndent(p, "", "  ")
}

// Validate 检查必填项。
func (p *Profile) Validate() error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return fmt.Errorf("节点名不能为空")
	}
	if len(p.Name) > 64 {
		return fmt.Errorf("节点名过长（最多 64 字符）")
	}
	p.Servers = strings.TrimSpace(p.Servers)
	p.Advertise = normalizeAdvertise(p.Advertise)
	return nil
}

// Normalize 返回清理后的副本。
func (p *Profile) Normalize() Profile {
	out := *p
	out.Name = strings.TrimSpace(out.Name)
	out.Servers = strings.TrimSpace(out.Servers)
	out.Advertise = normalizeAdvertise(out.Advertise)
	return out
}

func normalizeAdvertise(items []string) []string {
	var out []string
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}
