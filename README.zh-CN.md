# SyncMesh

[English](./README.md) | **中文**

SyncMesh 是一个无中心、多主节点的命令行文件同步工具，适合在手动配置的可信节点之间进行可控、可预期的同步。

SyncMesh 是一个多主、手动配置、无中心的文件同步工具（Phase 1: CLI）。

它面向小型可信环境设计，要求节点预先已知，并且同步行为显式、可预测。

## 特性亮点

- 多主同步，无中心协调器
- 支持新增、修改、删除的传播
- 基于墓碑标记的删除同步（`Deleted=true`）
- 通过交互式 CLI 进行冲突检测与解决
- 可重复执行同步（幂等行为）
- 轻量级 HTTP 协议（`/index`、`/file`、`/delete`）
- 针对临时网络故障的重试与指数退避
- `status` 和 `sync --dry-run` 规划模式
- 可选的 Bearer Token 认证

## 当前范围（Phase 1）

已实现：

- 手动配置对端节点
- 文件级快照与差异计算
- 基础状态机（`Idle -> Scanning -> Diffing -> Conflict -> Syncing -> UpdateIndex -> Idle`）
- 双节点与多节点同步工作流

本阶段未实现：

- 自动发现节点
- GUI
- 重命名检测（按删除 + 新增处理）
- 文件历史或版本浏览
- 块级增量同步
- 权限/ACL 同步
- 分布式共识算法
- 传输加密（TLS）

## 安装

要求：

- Go 1.21+

从源码构建：

```bash
go build -o syncmesh ./cmd/syncmesh
```

或使用 Makefile：

```bash
make build
```

## 快速开始

在两个不同目录或主机上运行两个节点。

节点 A：

```bash
mkdir nodeA && cd nodeA
syncmesh init
syncmesh config set-token my-shared-token
syncmesh peer add nodeB 127.0.0.1:9001
syncmesh serve --addr :9000
```

节点 B：

```bash
mkdir nodeB && cd nodeB
syncmesh init
syncmesh config set-token my-shared-token
syncmesh peer add nodeA 127.0.0.1:9000
syncmesh serve --addr :9001
```

然后在任一侧执行同步：

```bash
syncmesh sync
```

## 认证

配置后，请求必须包含：

```http
Authorization: Bearer <token>
```

Token 优先级：

1. `--auth-token`
2. `SYNCMESH_AUTH_TOKEN`
3. `.sync/config.json` 中的 `auth_token`

常用命令：

```bash
syncmesh config set-token <token>
syncmesh config show
```

## 命令

- `syncmesh init`
- `syncmesh peer add <name> <addr>`
- `syncmesh peer remove <name>`
- `syncmesh peer list`
- `syncmesh config set-token <token>`
- `syncmesh config show`
- `syncmesh serve [--addr :9000] [--read-only] [--auth-token token]`
- `syncmesh sync [--dry-run] [--peer name1,name2] [--verbose] [--auth-token token]`
- `syncmesh status [--peer name1,name2] [--verbose] [--auth-token token]`

示例：

```bash
syncmesh status
syncmesh sync --dry-run --peer nodeB --verbose
syncmesh serve --addr :9001 --read-only
```

## 数据布局

`syncmesh init` 会创建：

```text
.sync/
  node_id
  index.json
  peers.json
  config.json
```

## 开发

运行测试：

```bash
go test ./...
```

或：

```bash
make test
```

常用目标：

- `make fmt`
- `make vet`
- `make build`
- `make build-cross`

## 安全说明

- Phase 1 使用明文 HTTP 和 Bearer Token 认证。
- 目前尚未内置 TLS。
- 仅建议在可信的私有网络中使用，或放在安全隧道 / 反向代理之后。

## 路线图

计划中的后续工作：

- 加密传输（TLS）
- 更完善的认证模型（密钥轮换 / 按节点凭证）
- 更好的冲突处理体验与非交互策略
- 可选的增量传输优化

## 贡献

欢迎提交 Issue 和 Pull Request。

如果你计划进行较大的改动，建议先开一个 Issue 讨论范围和设计。

## 许可证

Apache License 2.0，详见 [LICENSE](./LICENSE)。
