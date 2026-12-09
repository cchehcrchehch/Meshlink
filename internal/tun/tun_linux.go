//go:build linux

// Package tun 封装 Linux TUN 设备的创建与接口配置。
package tun

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const (
	tunSetIFF = 0x400454ca
	iffTun    = 0x0001
	iffNoPI   = 0x1000
	ifreqSize = 40 // struct ifreq: 16 字节名称 + 24 字节联合体
	ifNameLen = 16
)

// Device 是一个已打开的 TUN 接口，Read/Write 直接收发 IP 包。
type Device struct {
	f    *os.File
	name string
}

// Open 创建（或附着）名为 name 的 TUN 接口。需要 CAP_NET_ADMIN。
func Open(name string) (*Device, error) {
	f, err := os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/net/tun: %w", err)
	}
	var ifr [ifreqSize]byte
	if len(name) >= ifNameLen {
		f.Close()
		return nil, fmt.Errorf("tun 名称过长: %s", name)
	}
	copy(ifr[:ifNameLen], name)
	*(*uint16)(unsafe.Pointer(&ifr[ifNameLen])) = iffTun | iffNoPI
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), tunSetIFF, uintptr(unsafe.Pointer(&ifr[0])))
	if errno != 0 {
		f.Close()
		return nil, fmt.Errorf("TUNSETIFF: %w", errno)
	}
	realName := name
	if i := indexByte(ifr[:ifNameLen], 0); i >= 0 {
		realName = string(ifr[:i])
	}
	return &Device{f: f, name: realName}, nil
}

func indexByte(b []byte, c byte) int {
	for i, v := range b {
		if v == c {
			return i
		}
	}
	return -1
}

// Name 返回内核实际分配的接口名。
func (d *Device) Name() string { return d.name }

// Read 读取一个 IP 包。
func (d *Device) Read(p []byte) (int, error) { return d.f.Read(p) }

// Write 写入一个 IP 包。
func (d *Device) Write(p []byte) (int, error) { return d.f.Write(p) }

// Close 关闭设备。
func (d *Device) Close() error { return d.f.Close() }

// FromFD 接管一个已存在的 tun 文件描述符（Android VpnService 提供），不做接口配置。
func FromFD(fd int) (*Device, error) {
	if fd < 0 {
		return nil, errors.New("无效的 tun fd")
	}
	f := os.NewFile(uintptr(fd), "tun")
	if f == nil {
		return nil, errors.New("无法接管 tun fd")
	}
	return &Device{f: f, name: "vpn"}, nil
}

// AddRoute 把子网路由指向本接口，已存在时视为成功。
func (d *Device) AddRoute(cidr string) error {
	cmd := exec.Command("ip", "route", "add", cidr, "dev", d.name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "File exists") {
			return nil
		}
		return fmt.Errorf("ip route add %s: %v (%s)", cidr, err, msg)
	}
	return nil
}

// RemoveRoute 删除本接口上的子网路由，不存在时忽略错误。
func (d *Device) RemoveRoute(cidr string) error {
	out, err := exec.Command("ip", "route", "del", cidr, "dev", d.name).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "No such process") || strings.Contains(msg, "No such file") {
			return nil
		}
		return fmt.Errorf("ip route del %s: %v (%s)", cidr, err, msg)
	}
	return nil
}

// Configure 通过 iproute2 为接口配置 IPv4、IPv6 地址与 MTU 并启用。v6 可为空。
func (d *Device) Configure(v4, v6 string, mtu int) error {
	steps := [][]string{
		{"link", "set", "dev", d.name, "mtu", fmt.Sprint(mtu)},
		{"addr", "add", v4 + "/24", "dev", d.name},
		{"link", "set", "dev", d.name, "up"},
	}
	if v6 != "" {
		// IPv6 地址需在接口启用后添加。
		steps = append(steps, []string{"addr", "add", v6 + "/64", "dev", d.name})
	}
	for _, args := range steps {
		cmd := exec.Command("ip", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			// 地址已存在不视为错误，便于重启。
			if strings.Contains(msg, "File exists") || strings.Contains(msg, "already assigned") {
				continue
			}
			return fmt.Errorf("ip %s: %v (%s)", strings.Join(args, " "), err, msg)
		}
	}
	return nil
}
