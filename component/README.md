# Meshlink 科元创组件

本目录是 Meshlink 的 `.kyc` 组件源码（页面 UI + 权限桥），由科元创平台加载。

## 打包

```sh
go run ./tools/packkyc -src component -out dist/meshlink-0.2.0.kyc
```

或在仓库根目录执行 `make component`（如提供 Makefile）。

## 安装

科元创 → 商店 → 导入 `.kyc`，选择打包产物即可；也可分享给其他设备导入。

## 结构

```
component/
├── manifest.json   组件清单（id/name/version/entry/permissions）
├── index.html      入口页面
├── style.css       样式（跟随系统深浅色）
├── app.js          交互、配置存储与 KYC 权限调用
└── icon.svg        图标
```

## 权限

| 权限键 | 用途 |
| --- | --- |
| vpn | 建立系统 VPN（TUN）连接 |
| notifications | 连接状态通知 |
| network_state | 读取网络状态 |
| internet | 访问信令与中继服务器 |

组件内通过 `KYC.requestPermission('vpn', 'meshlink-vpn')` 申请，结果经
`window.__kycCallback` 返回。

## 配置档案

设置页可编辑、复制与导入 `.mlk` JSON；格式见仓库 `docs/profile.md`，
配置保存在组件本地 `localStorage`（键 `meshlink.profile`）。

## 运行要求

需要科元创 **0.6.0+（arm64）**：平台内置 Meshlink 原生网络运行时，组件通过
`KYC.networkStart/networkStop/networkStatus` 控制 TUN 与组网。旧版本平台会
提示当前环境不支持网络接口。
