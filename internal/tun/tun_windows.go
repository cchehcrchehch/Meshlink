//go:build windows

// Package tun 在 Windows 上通过 wintun.dll 提供 TUN 接口。
// 运行目录或 PATH 中需要有 wintun.dll（WireGuard 官方发布）。
package tun

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const errorNoMoreItems = 259

var (
	wintunDLL                = syscall.NewLazyDLL("wintun.dll")
	procCreateAdapter        = wintunDLL.NewProc("WintunCreateAdapter")
	procCloseAdapter         = wintunDLL.NewProc("WintunCloseAdapter")
	procStartSession         = wintunDLL.NewProc("WintunStartSession")
	procEndSession           = wintunDLL.NewProc("WintunEndSession")
	procReceivePacket        = wintunDLL.NewProc("WintunReceivePacket")
	procReleaseReceivePacket = wintunDLL.NewProc("WintunReleaseReceivePacket")
	procAllocateSendPacket   = wintunDLL.NewProc("WintunAllocateSendPacket")
	procSendPacket           = wintunDLL.NewProc("WintunSendPacket")
	procGetReadWaitEvent     = wintunDLL.NewProc("WintunGetReadWaitEvent")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// Device 是一个已启动的 Wintun 会话，Read/Write 直接收发 IP 包。
type Device struct {
	name    string
	adapter uintptr
	session uintptr
	event   uintptr
}

// FromFD 在 Windows 上不支持，仅用于满足跨平台接口一致性。
func FromFD(fd int) (*Device, error) {
	return nil, errors.New("Windows 不支持从 fd 接管 TUN")
}

// Open 创建（或附着同名）Wintun 适配器并启动会话。需要管理员权限。
func Open(name string) (*Device, error) {
	if err := procCreateAdapter.Find(); err != nil {
		return nil, errors.New("未找到 wintun.dll，请将其放在程序同目录或 PATH 中")
	}
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	tunnelPtr, err := syscall.UTF16PtrFromString("Meshlink")
	if err != nil {
		return nil, err
	}
	var requestedGUID guid
	adapter, _, callErr := procCreateAdapter.Call(
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(unsafe.Pointer(tunnelPtr)),
		uintptr(unsafe.Pointer(&requestedGUID)),
	)
	if adapter == 0 {
		return nil, fmt.Errorf("WintunCreateAdapter: %v", callErr)
	}
	const ringCapacity = 0x400000
	session, _, callErr := procStartSession.Call(adapter, ringCapacity)
	if session == 0 {
		procCloseAdapter.Call(adapter)
		return nil, fmt.Errorf("WintunStartSession: %v", callErr)
	}
	event, _, callErr := procGetReadWaitEvent.Call(session)
	if event == 0 {
		procEndSession.Call(session)
		procCloseAdapter.Call(adapter)
		return nil, fmt.Errorf("WintunGetReadWaitEvent: %v", callErr)
	}
	return &Device{name: name, adapter: adapter, session: session, event: event}, nil
}

// Name 返回适配器名。
func (d *Device) Name() string { return d.name }

// Read 读取一个 IP 包，无数据时阻塞在会话事件上。
func (d *Device) Read(p []byte) (int, error) {
	for {
		var size uint32
		packet, _, _ := procReceivePacket.Call(d.session, uintptr(unsafe.Pointer(&size)))
		if packet != 0 {
			src := unsafe.Slice((*byte)(unsafe.Pointer(packet)), size)
			n := copy(p, src)
			procReleaseReceivePacket.Call(d.session, packet)
			return n, nil
		}
		if _, err := syscall.WaitForSingleObject(syscall.Handle(d.event), syscall.INFINITE); err != nil {
			return 0, err
		}
	}
}

// Write 发送一个 IP 包。环形缓冲区满时短暂重试。
func (d *Device) Write(p []byte) (int, error) {
	for {
		packet, _, callErr := procAllocateSendPacket.Call(d.session, uintptr(len(p)))
		if packet != 0 {
			dst := unsafe.Slice((*byte)(unsafe.Pointer(packet)), len(p))
			copy(dst, p)
			procSendPacket.Call(d.session, packet)
			return len(p), nil
		}
		if errno, ok := callErr.(syscall.Errno); ok && errno == errorNoMoreItems {
			return 0, errors.New("wintun 会话已关闭")
		}
		time.Sleep(time.Millisecond)
	}
}

// Close 结束会话并关闭适配器。
func (d *Device) Close() error {
	procEndSession.Call(d.session)
	procCloseAdapter.Call(d.adapter)
	return nil
}

// AddRoute 把子网路由指向 Wintun 适配器。
func (d *Device) AddRoute(cidr string) error {
	family := "ipv4"
	if strings.Contains(cidr, ":") {
		family = "ipv6"
	}
	out, err := exec.Command("netsh", "interface", family, "add", "route", cidr, d.name).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "already exists") || strings.Contains(msg, "已存在") {
			return nil
		}
		return fmt.Errorf("netsh add route %s: %v (%s)", cidr, err, msg)
	}
	return nil
}

// RemoveRoute 删除 Wintun 适配器上的子网路由。
func (d *Device) RemoveRoute(cidr string) error {
	family := "ipv4"
	if strings.Contains(cidr, ":") {
		family = "ipv6"
	}
	out, err := exec.Command("netsh", "interface", family, "delete", "route", cidr, d.name).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "not found") || strings.Contains(msg, "找不到") {
			return nil
		}
		return fmt.Errorf("netsh delete route %s: %v (%s)", cidr, err, msg)
	}
	return nil
}

// Configure 通过 netsh 配置地址、MTU 并启用接口。
func (d *Device) Configure(v4, v6 string, mtu int) error {
	steps := [][]string{
		{"interface", "ipv4", "set", "address", "name=" + d.name, "static", v4, "255.255.255.0"},
		{"interface", "ipv4", "set", "subinterface", "name=" + d.name, fmt.Sprintf("mtu=%d", mtu), "store=active"},
		{"interface", "set", "interface", d.name, "enable"},
	}
	if v6 != "" {
		steps = append(steps, []string{"interface", "ipv6", "add", "address", d.name, v6})
	}
	for _, args := range steps {
		out, err := exec.Command("netsh", args...).CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if strings.Contains(msg, "already exists") || strings.Contains(msg, "已存在") {
				continue
			}
			return fmt.Errorf("netsh %s: %v (%s)", strings.Join(args, " "), err, msg)
		}
	}
	return nil
}
