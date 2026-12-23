# ROADMAP（目标方向）

## 0.0.x 基线稳定
- [x] 0.0.1 版本号/文档体系，Linux/Windows 构建验证
- [ ] 0.0.2 NAT 穿透增强（STUN、UPnP、TCP 回退）
- [ ] 0.0.3 节点稳定虚拟 IP、节点身份与 ACL
- [ ] 0.0.4 断线重连/后台保活、日志与状态接口优化

## 0.1.x 对标 ZeroTier / EasyTier / Tailscale 等组网工具
- [ ] 中心化控制器（成员授权、虚拟 IP、ACL 下发）
- [ ] L2 网桥 / ARP 代理 / 广播组播（SD-LAN）
- [ ] 站点子网发布与自动 NAT 转发脚本

## 0.2.x SD-WAN
- [ ] 多路径质量探测（延迟/抖动/丢包）与策略选路
- [ ] 主备切换、加权负载均衡、QoS

## 平台
- Linux / Windows / Android 先行；macOS / iOS / iPadOS / HarmonyOS 后续迭代
