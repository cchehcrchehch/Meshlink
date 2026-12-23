# Meshlink 配置档案（.mlk）

`.mlk` 是 Meshlink 的节点配置档案，JSON 格式，可在客户端之间导入、导出与分享。

## 格式

```json
{
  "version": 1,
  "name": "node-a",
  "servers": "tcp://signal.example.com:7000,backup.example.com",
  "relay": false,
  "network_name": "home",
  "network_secret": "shared-secret",
  "advertise": ["10.0.0.0/24"]
}
```

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| version | 否 | 档案版本，缺省为 1 |
| name | 是 | 节点名称，最多 64 字符 |
| servers | 否 | 信令服务器，逗号分隔，可带 `tcp://` 前缀；留空则无法上线 |
| relay | 否 | 是否作为中继节点转发 |
| network_name | 否 | 网络名称，用于隔离不同组网 |
| network_secret | 否 | 网络密钥 |
| advertise | 否 | 对其他节点暴露的子网 CIDR 列表 |

## 校验规则

- `name` 不能为空，超长会被拒绝；
- `advertise` 中的空项会被忽略；
- 未知字段保持兼容，解析时忽略；
- 服务端与客户端共用 `internal/profile` 包进行解析与规范化。

## 使用方式

- Android：设置 → 配置 → 导出并分享 / 导入配置；
- 导出时由 `mobile.ExportProfile` 规范化后写入 `cache/exports/<name>.mlk`；
- 导入接受任意来源的 `.mlk` JSON 文件。

## Go 示例

```go
import "meshlink/internal/profile"

p, err := profile.Parse(data)
if err != nil {
    return err
}
data, err = p.Marshal()
```

## 安全提示

`.mlk` 可能包含网络密钥，分享前请确认接收方可信；不要提交到公开仓库。
