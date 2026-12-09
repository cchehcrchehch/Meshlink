//go:build !linux && !windows

// Package tun 在没有原生实现的平台上返回不支持，保证程序仍可编译。
package tun

import "errors"

// Device 是空实现，仅满足接口。
type Device struct{}

// Open 始终返回不支持。
func Open(name string) (*Device, error) {
	return nil, errors.New("当前平台暂不支持 TUN，请使用 Linux 或 Windows")
}

// FromFD 在不支持的平台恒返回错误。
func FromFD(fd int) (*Device, error) {
	return nil, errors.New("当前平台不支持从 fd 接管 TUN")
}

// Name 返回空名。
func (d *Device) Name() string { return "" }

// Read 恒返回错误。
func (d *Device) Read(p []byte) (int, error) { return 0, errors.New("not supported") }

// Write 恒返回错误。
func (d *Device) Write(p []byte) (int, error) { return 0, errors.New("not supported") }

// Close 无操作。
func (d *Device) Close() error { return nil }

// AddRoute 在不支持的平台无操作（Android 由 VpnService 预先添加）。
func (d *Device) AddRoute(cidr string) error { return nil }

// RemoveRoute 在不支持的平台无操作。
func (d *Device) RemoveRoute(cidr string) error { return nil }

// Configure 恒返回错误。
func (d *Device) Configure(v4, v6 string, mtu int) error {
	return errors.New("not supported")
}
