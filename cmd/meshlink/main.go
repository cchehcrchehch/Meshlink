// Command meshlink 是一套异地组网工具：服务器负责信令与中继，节点之间优先 P2P 直连。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"meshlink/internal/client"
	"meshlink/internal/server"
)

// fileConfig 是 -config 指定的配置文件结构。命令行参数会覆盖同名配置。
type fileConfig struct {
	Mode          string   `json:"mode"`
	Name          string   `json:"name"`
	Listen        string   `json:"listen"`
	Servers       string   `json:"servers"`
	Tun           string   `json:"tun"`
	Relay         bool     `json:"relay"`
	NetworkName   string   `json:"network_name"`
	NetworkSecret string   `json:"network_secret"`
	Advertise     []string `json:"advertise"`
	UIAddr        string   `json:"ui_addr"`
	Chat          bool     `json:"chat"`
	ShareDir      string   `json:"share_dir"`
}

func main() {
	var (
		mode    = flag.String("mode", "", "运行模式: server 或 client")
		name    = flag.String("name", "", "节点名（需唯一，用于生成节点 ID）")
		listen  = flag.String("listen", ":7800", "server 模式: 监听地址（TCP 信令 + UDP 数据）")
		srv     = flag.String("server", "", "client 模式: 信令服务器 host:port，可用逗号分隔多个入口或域名")
		tunName = flag.String("tun", "ml0", "client 模式: TUN 接口名")
		relay   = flag.Bool("relay", false, "client 模式: 允许本节点为中继节点，转发其他节点流量")
		network = flag.String("network", "", "网络名，服务器与所有节点需一致")
		secret  = flag.String("network-secret", "", "网络共享密钥，用于节点认证")
		adv     = flag.String("advertise", "", "client 模式: 代理暴露的子网，逗号分隔，如 192.168.1.0/24")
		uiAddr  = flag.String("ui", "127.0.0.1:7801", "client 模式: 本地 Web 控制台地址，留空则关闭")
		chat    = flag.Bool("chat", true, "client 模式: 启用虚拟网段聊天室（监听虚拟IP:7802）")
		share   = flag.String("share", "", "client 模式: 通过虚拟网段共享的目录（监听虚拟IP:7803）")
		cfgPath = flag.String("config", "", "配置文件路径（JSON），命令行参数优先")
	)
	flag.Parse()

	cfg := fileConfig{}
	if *cfgPath != "" {
		data, err := os.ReadFile(*cfgPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取配置失败: %v\n", err)
			os.Exit(2)
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			fmt.Fprintf(os.Stderr, "解析配置失败: %v\n", err)
			os.Exit(2)
		}
	}

	// 命令行显式给出的参数优先于配置文件。
	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
	pick := func(flagName string, cli *string, cfgValue string) string {
		if set[flagName] {
			return *cli
		}
		if cfgValue != "" {
			return cfgValue
		}
		return *cli
	}

	modeVal := pick("mode", mode, cfg.Mode)
	nameVal := pick("name", name, cfg.Name)
	listenVal := pick("listen", listen, cfg.Listen)
	srvVal := pick("server", srv, cfg.Servers)
	tunVal := pick("tun", tunName, cfg.Tun)
	networkVal := pick("network", network, cfg.NetworkName)
	secretVal := pick("network-secret", secret, cfg.NetworkSecret)
	advVal := pick("advertise", adv, strings.Join(cfg.Advertise, ","))
	uiVal := pick("ui", uiAddr, cfg.UIAddr)
	shareVal := pick("share", share, cfg.ShareDir)
	chatVal := *chat || cfg.Chat
	relayVal := *relay || cfg.Relay

	if nameVal == "" {
		fmt.Fprintln(os.Stderr, "必须指定 name（命令行 -name 或配置文件 name）")
		os.Exit(2)
	}

	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	switch modeVal {
	case "server":
		if err := server.New(nameVal, networkVal, secretVal).Run(listenVal); err != nil {
			log.Fatalf("服务器退出: %v", err)
		}
	case "client":
		if srvVal == "" {
			fmt.Fprintln(os.Stderr, "client 模式必须指定 server")
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		opts := client.Options{
			Name:          nameVal,
			Servers:       srvVal,
			TunName:       tunVal,
			Relay:         relayVal,
			NetworkName:   networkVal,
			NetworkSecret: secretVal,
			Advertise:     strings.Split(advVal, ","),
			UIAddr:        uiVal,
			Chat:          chatVal,
			ShareDir:      shareVal,
		}
		if err := client.New(opts).Run(ctx); err != nil {
			log.Fatalf("节点退出: %v", err)
		}
	default:
		fmt.Fprintln(os.Stderr, "mode 必须是 server 或 client")
		os.Exit(2)
	}
}
