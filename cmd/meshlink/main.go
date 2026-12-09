// Command meshlink 是一套异地组网工具：服务器负责信令与中继，节点之间优先 P2P 直连。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"meshlink/internal/client"
	"meshlink/internal/server"
)

func main() {
	var (
		mode   = flag.String("mode", "", "运行模式: server 或 client")
		name   = flag.String("name", "", "节点名（需唯一，用于生成节点 ID）")
		listen = flag.String("listen", ":7800", "server 模式: 监听地址（TCP 信令 + UDP 数据）")
		srv    = flag.String("server", "", "client 模式: 信令服务器 host:port，可用逗号分隔多个入口或域名")
		tun    = flag.String("tun", "ml0", "client 模式: TUN 接口名")
		relay  = flag.Bool("relay", false, "client 模式: 允许本节点为中继节点，转发其他节点流量")
	)
	flag.Parse()

	if *name == "" {
		fmt.Fprintln(os.Stderr, "必须指定 -name")
		os.Exit(2)
	}

	log.SetFlags(log.LstdFlags | log.Lmicroseconds)

	switch *mode {
	case "server":
		if err := server.New(*name).Run(*listen); err != nil {
			log.Fatalf("服务器退出: %v", err)
		}
	case "client":
		if *srv == "" {
			fmt.Fprintln(os.Stderr, "client 模式必须指定 -server")
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		if err := client.New(*name, *srv, *tun, *relay).Run(ctx); err != nil {
			log.Fatalf("节点退出: %v", err)
		}
	default:
		fmt.Fprintln(os.Stderr, "-mode 必须是 server 或 client")
		os.Exit(2)
	}
}
