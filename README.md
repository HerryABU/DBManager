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

## 数据库管理向导（WebUI 默认首页）

「数据库管理」页按三步工作流组织：

1. **选择数据库种类**：SQLite / MySQL(MariaDB) / PostgreSQL / Redis
2. **选择数据库**：列出该种类下已保存连接对应的数据库与自动发现的数据库，点击「管理 & 修改」进入对应管理页（SQL 工作区 / Redis 浏览器）
3. **创建数据库**：选择种类后点击「+ 创建数据库」，创建成功自动保存为连接并打开管理

| 种类 | 创建行为 | 可选参数 |
|---|---|---|
| SQLite | 新建 `.db` 文件（不覆盖已有文件；默认保存到 `<data_dir>/databases/<名称>.db`） | 自定义文件路径 |
| MySQL / MariaDB | 在选定服务器执行 `CREATE DATABASE ... CHARACTER SET utf8mb4` | 同时创建用户（`CREATE USER` + `GRANT ALL`）并以其凭据保存连接 |
| PostgreSQL | 在选定服务器执行 `CREATE DATABASE` | 同时创建登录角色（`CREATE ROLE ... LOGIN PASSWORD`）并设为库 owner |
| Redis | 绑定逻辑 DB 号并验证连接（Redis 本身没有 CREATE DATABASE） | 写入初始 String 键值及 TTL |

API：`GET /api/dbmanage/catalog` 返回按种类分组的数据库与服务器；`POST /api/dbmanage/create` 创建数据库并保存连接；`POST /api/dbmanage/open` 将自动发现的数据库解析为连接（SQLite 自动建连接，MySQL/PostgreSQL 复用已保存服务器凭据）。

## 在线编辑

- **自动显示**：选择连接后自动预览首个表的数据（无需点击「执行」）；点击左侧表名立即自动执行 `SELECT` 并展示结果；数据浏览页选择表或切换 Schema 自动加载数据；修改行/结构后自动刷新列表、结构与结果。
- **数据行**：数据浏览页支持新增行、按主键编辑行（明确区分 NULL 与空串）、删除行（二次确认），全部参数化执行。
- **表结构**：支持新建/删除表、增删列、增删索引，破坏性 DDL 需二次确认；类型白名单与标识符转义防注入。
- **Redis**：支持新建 String Key、按类型编辑 String/Hash/List/Set/ZSet 值、设置/清除 TTL、删除 Key、FlushDB（二次确认）。

## 修改密码

WebUI 在「连接管理」卡片（MySQL / PostgreSQL / Redis 连接的「改密」按钮）与「数据库管理」向导第 2 步的「修改密码」按钮提供修改账号密码：

| 类型 | 执行方式 |
|---|---|
| MySQL / MariaDB | `ALTER USER '账号'@'主机' IDENTIFIED BY ...`；当前连接账号通过 `CURRENT_USER()` 自动解析主机，其他账号从 `mysql.user` 查找 |
| PostgreSQL | `ALTER ROLE "账号" WITH PASSWORD ...`（账号不存在会报错） |
| Redis | `CONFIG SET requirepass ...` 修改默认用户密码（或 `ACL SETUSER <用户> >密码`） |
| SQLite | 不支持密码（返回明确提示） |

修改成功后自动同步本工具中匹配该服务器（及账号）的已保存连接密码，业务语句与日志中密码以 `<redacted>` 替代。API：`POST /api/password/change`（`type`、`connection_id` 或 `host/port/user/password`、`target_user`、`new_password`，Redis 可选 `target_user` 指定 ACL 用户）。

## 自动探测与内容查找

本机（Windows / Linux / macOS）与远程 SSH 主机均可自动探测：

- 已安装的数据库软件（可执行文件、版本、服务状态、配置文件、数据目录）
- 数据库软件数据目录中的数据库（MySQL/MariaDB `datadir`、PostgreSQL `pg_lsclusters`、Redis `dir/dbfilename`）以及常见目录下的 SQLite 文件
- 列出数据库内容时**自动执行查找**：连接数据库并列出表、列及前 20 行预览；需要账号密码的服务会标记「需凭据」，可在连接管理中补充后重新查找

入口：WebUI「自动探测」页（默认勾选同时自动查找内容）、TUI 连接页按 `g`、CLI `dbmanager cli discover --inspect`。远程主机在「远程服务器」页扫描后，点击数据目录中的数据库会自动建隧道或 SFTP 拉取并查找内容。

```bash
./dbmanager cli discover --inspect --json
```

## 远程服务器管理

添加 `ssh` 类型连接后，WebUI「远程服务器」页、TUI（连接页按 `r`）与 CLI 均可自动扫描远程主机：

- 数据库软件与 systemd 服务（含二进制路径、ExecStart、运行状态）、配置文件位置
- 监听的数据库端口（3306/5432/6379/27017 等），自动区分是否需要 SSH 隧道
- 常见目录下的 SQLite/数据库文件（可自定义根目录、深度与上限）

对监听端口可一键建立本地 `127.0.0.1` SSH 隧道并生成对应 MySQL/PostgreSQL/Redis 连接；对数据库文件可通过 SFTP 拉取到本地并建连。隧道仅监听本地回环，进程退出自动释放。

```bash
./dbmanager cli conn add --name remote --type ssh --host <host> --user <user> --password <pwd>
./dbmanager cli remote scan --conn <id> --json
./dbmanager cli remote tunnel --conn <id> --port 3306
./dbmanager cli remote fetch --conn <id> --remote-path /path/to/app.db
```

## 认证（可选）

默认本地免登录；设置 `DBM_AUTH_USER` 与 `DBM_AUTH_PASSWORD` 后开启 HMAC 签名的 HttpOnly Session Cookie 登录，未登录访问 API 返回 401，前端自动弹出登录框。

## 后台常驻与持久化

`dbmanager web` 支持脱离终端/SSH 会话的后台常驻运行（setsid / DETACHED_PROCESS），启动后父进程立即返回：

```bash
./dbmanager web --daemon --addr 127.0.0.1:8080
./dbmanager web --status
./dbmanager web --stop
```

- PID 文件：`<data_dir>/dbmanager.pid`；实际监听地址写入 `<data_dir>/dbmanager.state`，`--status` 据此显示真实 URL
- 日志文件：`<data_dir>/dbmanager.log`
- 连接配置（凭据加密）、SFTP 拉取的数据库文件等持久化在数据目录，服务重启后仍然保留

### systemd 服务（Linux 开机自启）

`deploy/systemd/dbmanager.service` 提供常驻 unit 模板（`Restart=always`、`WantedBy=multi-user.target`）：

```bash
sudo install -m 0755 dbmanager /usr/local/bin/dbmanager
sudo mkdir -p /var/lib/dbmanager && sudo chmod 700 /var/lib/dbmanager
sudo cp deploy/systemd/dbmanager.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now dbmanager
sudo systemctl status dbmanager        # 查看状态
sudo journalctl -u dbmanager -f        # 查看日志
```

- 数据目录 `DBM_DATA_DIR=/var/lib/dbmanager`（凭据加密存储、密钥与连接配置），重启后保留
- 监听 `0.0.0.0:8080`，可从局域网访问；仅本机使用时可改为 `127.0.0.1:8080`
- 进程被终止后由 systemd 在 3 秒后自动拉起；主机重启后随 `multi-user.target` 自动启动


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
| `DBM_AUTH_USER` / `DBM_AUTH_PASSWORD` | 开启 WebUI 登录（默认免登录） |

连接密码使用 ChaCha20-Poly1305 加密落盘，列表和日志均不返回明文。危险 SQL / Redis 操作需二次确认。

## Web API

`GET/POST /api/connections`、`PUT/DELETE /api/connections/{id}`、`POST /api/connections/{id}/test`、`GET /api/connections/{id}/schemas`、`.../tables`、`.../columns`、`.../rows`、`POST /api/connections/{id}/query`、`POST/PUT/DELETE .../tables/{table}/rows`（行编辑）、`POST/DELETE .../schemas/{schema}/tables`（建/删表及列、索引）、`GET /api/scan`、`POST /api/scan/import`、`GET /api/redis/{id}/keys|key|info`、`POST /api/redis/{id}/ttl|flush|value`、`DELETE /api/redis/{id}/keys`、`POST /api/login|logout`、`GET /api/me`。错误统一为 `{ "code", "message", "detail" }`。

## 测试与 CI

```bash
go test ./...
go vet ./...
gofmt -l .
```

远程集成测试位于 `tests/integration/`，凭据仅通过环境变量传入（不写入仓库），未设置 `DBM_TEST_SSH_HOST` 时自动跳过，不影响 CI：

```bash
MSYS_NO_PATHCONV=1 DBM_TEST_SSH_HOST=<host> DBM_TEST_SSH_USER=<user> DBM_TEST_SSH_PASSWORD=<pwd> \
  DBM_TEST_TUNNEL_PORT=3306 DBM_TEST_TUNNEL_USER=<db-user> DBM_TEST_TUNNEL_PASSWORD=<db-pwd> \
  DBM_TEST_REMOTE_FILE=/path/to/app.db \
  go test -v -count=1 ./tests/integration
```

`.github/workflows/ci.yml` 在 Linux/Windows/macOS 三平台执行格式检查、vet、测试与原生构建，并用 `go-licenses` 校验依赖许可兼容性；另以 `CGO_ENABLED=0` 交叉编译 linux/windows/darwin × amd64/arm64 共 6 个目标，产出 `dbmanager-<os>-<arch>[.exe]` 与 `.sha256` 校验文件并上传为 Artifacts。
