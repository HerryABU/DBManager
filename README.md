# DBManager

独立运行的数据库统一管理工具，单二进制提供 **WebUI / CLI / TUI** 三形态，支持 MySQL/MariaDB、PostgreSQL、SQLite、Redis。AGPL-3.0-or-later。

## 构建

```bash
go build -o dbmanager ./cmd/dbmanager
```

## 启动

```bash
# WebUI（默认仅监听 127.0.0.1:8080）
./dbmanager web
./dbmanager web --addr 127.0.0.1:8080 --base-path /dbm

# TUI
./dbmanager tui

# CLI
./dbmanager cli conn list --json
./dbmanager cli conn add --name local --type sqlite --file-path ./demo.db
./dbmanager cli sql --conn <id> --query "SELECT 1" --json
./dbmanager cli schema --conn <id> --db main --table items
./dbmanager cli redis keys --conn <id> --match "*" --count 100
./dbmanager cli scan --dir /path/to/data --depth 3 --add --json
```

WebUI 的「目录扫描」页可递归发现 `.db/.sqlite/.sqlite3/.db3/.s3db/.sdb` 文件并一键导入为 SQLite 连接；可用 `DBM_SCAN_ROOTS`（分号或逗号分隔）限制允许扫描的根目录。

## 配置与密钥

配置文件默认位于 `%LOCALAPPDATA%\dbmanager\config.json`（Linux/macOS: `~/.config/dbmanager/config.json`），可用 `DBM_CONFIG` 指定。支持环境变量覆盖：

| 变量 | 说明 |
|------|------|
| `DBM_ADDR` | Web 监听地址，默认 `127.0.0.1:8080` |
| `DBM_BASE_PATH` | URL 基础路径，默认 `/` |
| `DBM_DATA_DIR` | 数据与密钥目录 |
| `DBM_LOG_LEVEL` | `debug\|info\|warn\|error` |
| `DBM_MASTER_KEY` | 主密钥；未设置时首次启动自动生成 `<data_dir>/master.key` 并提示备份 |
| `DBM_ALLOW_MULTI_STATEMENT` | 允许多语句 SQL，默认 `false` |
| `DBM_DISABLE_DANGEROUS_REDIS` | 禁用 FlushDB/FlushAll/批量删除，默认 `false` |
| `DBM_SCAN_ROOTS` | 目录扫描允许的根目录（分号/逗号分隔），默认不限 |

连接密码使用 ChaCha20-Poly1305 加密落盘，列表和日志均不返回明文。危险 SQL / Redis 操作需二次确认。

## Web API

`GET/POST /api/connections`、`PUT/DELETE /api/connections/{id}`、`POST /api/connections/{id}/test`、`GET /api/connections/{id}/schemas`、`.../tables`、`.../columns`、`.../rows`、`POST /api/connections/{id}/query`、`GET /api/redis/{id}/keys|key|info`、`POST /api/redis/{id}/ttl|flush`、`DELETE /api/redis/{id}/keys`。错误统一为 `{ "code", "message", "detail" }`。

## 测试

```bash
go test ./...
```
