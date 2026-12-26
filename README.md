# AutoAnime

在飞牛 fnOS 上跑一个 Linux 可执行文件，就能从浏览器管理 RSS 追番。文件内含 MyGo 网页客户端（WebAssembly）、HTTP API、SQLite 和 BT 引擎。**NAS 不需要安装 Go、Node.js、数据库、qBittorrent 或 Docker**。也可用独立的 MyGo macOS 客户端连接同一台 NAS。

## 飞牛：直接运行单文件

### 1. 选包和目录

通过 SSH 登录 NAS，执行 `uname -m`，按 **NAS** 而不是下载电脑的架构选文件。只有源码时，在开发机上按文末步骤构建。

| `uname -m` | 复制到 NAS 的文件 |
| --- | --- |
| `x86_64` | `dist/autoanime-linux-amd64` |
| `aarch64` / `arm64` | `dist/autoanime-linux-arm64` |

用 `sha256sum 文件名` 与可信来源的 `dist/SHA256SUMS` 中对应行核对。将文件改名为 `autoanime`，放在 NAS **本地持久卷**的独立目录中。这是命令行程序，不是 fnOS 应用中心安装包。请使用普通用户；在飞牛中给此用户该目录的读写和执行权限，不要用 root 或 `chmod 777`。

### 2. 前台启动

在 NAS 上进入放有 `autoanime` 的目录，用 Bash 运行下列代码。提示时输入密码管理器生成的随机密码（建议至少 20 位），不会写进命令历史。示例只监听本机，按 Ctrl+C 停止；断开终端后需要常驻请看下文的自启方式。

```bash
(
  set -eu
  umask 077
  chmod 700 ./autoanime
  mkdir -p data downloads
  chmod 700 data downloads
  IFS= read -rsp 'AutoAnime admin 密码：' AUTOANIME_PASSWORD
  printf '\n'
  [ "${#AUTOANIME_PASSWORD}" -ge 20 ] || { echo '请使用至少 20 位的密码'; exit 1; }
  export AUTOANIME_PASSWORD
  exec ./autoanime serve --bind 127.0.0.1:7890 \
    --data ./data --downloads ./downloads --interval 15m --max-active 3
)
```

- `--data` 保存 `autoanime.db`、订阅地址和种子元数据；`--downloads` 存放 `<infohash>/<种子名>`。不要将它们放在临时目录、公开共享目录或网络文件系统上。不要与其他实例共用，也不要让其他用户写入下载目录。
- `--interval 15m` 表示每 15 分钟检查订阅；`--max-active 3` 表示最多同时下载 3 个任务。两者都要大于零。
- `--bind` 是管理界面的监听地址。非回环监听必须设置 `AUTOANIME_PASSWORD`。即使是本机，也建议始终设密码；仅在本机通过回环地址访问时可省略。可用 `./autoanime serve --help` 核对全部选项。

### 3. 访问和检查

在自己的电脑上开一个终端，替换 SSH 用户名与 NAS 地址后运行，保持连接：

```sh
ssh -N -L 127.0.0.1:17890:127.0.0.1:7890 用户名@NAS地址
```

在现代浏览器打开 **http://127.0.0.1:17890/**，使用 `admin` 和刚才的密码登录。若电脑上有 curl，可另开终端检查（第二条会提示输入密码，不输出含私密 RSS 地址的响应体）：

```sh
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:17890/api/state           # 应为 401
curl -sS -o /dev/null -w '%{http_code}\n' -u admin http://127.0.0.1:17890/api/state  # 应为 200
```

服务只提供 HTTP，**Basic 认证不加密密码**。跨机优先用上述隧道，或在 NAS 同机配置 HTTPS 反向代理，转发根路径及 `/api/`，保留外部 `Host`（含非默认端口）和 `Authorization`。确需局域网直连时，将 `--bind` 改成 NAS 实际内网地址（例如 `192.168.1.30:7890`），只允许可信客户端访问这个 TCP 端口。不要开放到公网或做路由器端口转发。

### 4. 开机自启（可选，适用于可管理 systemd 的 fnOS）

先停掉前台进程。确认 `systemctl` 可用，由管理员安装服务，服务本身仍以普通用户运行：

1. 将 [deploy/autoanime.service](deploy/autoanime.service) 保存到程序旁，命名为 `autoanime.service`。把 `User=` 改为上述普通用户的用户名，`WorkingDirectory=` 改为第 2 步所在目录的实际绝对路径（`pwd`），这样重启仍会找到相同的 `data` 和 `downloads`。按需修改 `ExecStart=` 中的监听地址。
2. 将验证过的程序装入独立目录，创建仅 root 可读的密码文件。用 `sudoedit` 在文件中填写一行 `AUTOANIME_PASSWORD=实际的随机长密码`；建议用随机字母数字或十六进制，避免配置文件转义问题。

```sh
sudo install -D -m 0755 ./autoanime /opt/autoanime/autoanime
sudo touch /etc/autoanime.env
sudo chmod 600 /etc/autoanime.env
sudoedit /etc/autoanime.env
```

3. 检查服务文件，安装并启动：

```sh
sudo install -m 0644 ./autoanime.service /etc/systemd/system/autoanime.service
sudo systemctl daemon-reload
sudo systemctl enable --now autoanime.service
sudo systemctl status autoanime.service
sudo journalctl -u autoanime.service -n 50 --no-pager
```

修改密码后执行 `sudo systemctl restart autoanime.service`；修改服务文件还需先重新安装并执行 `daemon-reload`。重启 NAS 后可用 `systemctl is-active autoanime.service` 和上面的 HTTP 检查确认恢复。不要同时启动前台、systemd 和容器实例。

## 添加第一个订阅

1. 点「新建订阅」，填写名称和蜜柑 Mikan、ACG.RIP 等来源的 **RSS 地址**，不是搜索页或番剧详情页。只使用可信且有权下载的内容。
2. 包含和排除按标题匹配，不区分大小写，使用 Go 正则。例如包含 `1080p|2160p`，排除 `预告|合集`；留空不限制。先预览，确认筛选范围。
3. 默认把首次获取到的匹配条目作为基线，**只下载以后出现的新条目**。若要下载当前 RSS 中已有的匹配项，创建时开启补旧；它不是站点历史全集，注意磁盘余量。
4. 可手动同步、停用或删除订阅。停用不会暂停已有任务，删除订阅也不会清理下载。任务可暂停、继续或重试；同一 infohash 跨订阅去重。

### 边界与排错

- 支持 HTTP(S) RSS 和可获取的 BT v1 种子文件，不支持磁力链接、纯 v2 种子或网页解析。每次最多解析 4096 条 RSS 条目。URL 不支持内嵌用户名密码。RSS 和种子响应各限 4 MiB，最多 5 次重定向，请求超时 25 秒。默认不通过环境代理抓取。
- 内网地址默认被拒绝。只有可信自建源才考虑在 `serve` 后加 `--allow-private-feeds`：它会同时放开订阅和种子 URL 对内网的访问，**不放开 BT 内网 tracker**。
- 单个种子最多 256 个文件、131072 个分片，单片不超过 64 MiB，总大小不超过 1 TiB。程序不使用 webseed、自动 UPnP 映射或内网 tracker。下载时可能向其他节点上传数据并暴露公网 IP，完成后停止做种。没有可达的提供者时进度可能保持为零，开放管理端口无助于 BT 连通性。
- 若提示无法执行，先核对架构、执行位及卷是否以 `noexec` 挂载；必要时只把程序移到允许执行的位置，数据仍保留在持久卷。若下载失败，检查目录所有者、飞牛 ACL、可用空间以及种子是否仍可下载。不要直接运行下载所得的不可信文件。

## 可选：Docker Compose

使用支持 BuildKit 的 Docker 和新版 Compose。容器打包的是**已经构建好的二进制**，不在 NAS 编译。将 `Dockerfile`、`.dockerignore`、`deploy/compose.yaml`、`deploy/.env.example` 和匹配架构的 `dist/autoanime-linux-…` 按仓库目录结构放到 NAS，保留原始文件名。首次构建需能获取 Alpine 基础镜像。

1. 用运行服务的普通用户执行 `id -u`、`id -g` 获取数字 UID/GID。提前创建两个独立的本地目录并确认该用户能写入；容器不会替你创建宿主机目录。若沿用前面的目录，先停止并禁用原服务。
2. 在仓库根目录首次执行 `cp deploy/.env.example deploy/.env` 和 `chmod 600 deploy/.env`，编辑 `deploy/.env`：填入非零 UID/GID、两个宿主机绝对路径、随机强密码。默认发布到 `127.0.0.1:7890`；可用 `AUTOANIME_IP` 和 `AUTOANIME_PORT` 改宿主机地址和端口。容器内部监听 `0.0.0.0:7890`。不要把密码文件放进共享目录、提交到仓库或粘贴完整的 Compose 配置；有 Docker 管理权限的人也能读取环境变量。
3. 在仓库根目录运行：

```sh
docker compose --env-file deploy/.env -f deploy/compose.yaml config --quiet
docker compose --env-file deploy/.env -f deploy/compose.yaml up -d --build
docker compose --env-file deploy/.env -f deploy/compose.yaml ps
```

容器以指定 UID/GID 运行，根文件系统只读，`/data` 和 `/downloads` 分别绑定到两个宿主机目录。配置为 `unless-stopped`，随 Docker 服务恢复。访问方式和账号与单文件版相同。用 `docker compose --env-file deploy/.env -f deploy/compose.yaml down` 停止并移除容器，不会清空上述绑定目录。

## 备份、升级和恢复

**先停机再备份**：前台按 Ctrl+C，systemd 用 `sudo systemctl stop autoanime.service`，Compose 用上面的 `down`。等待服务退出后，一起备份完整的 `data`、`downloads` 和启动配置。数据库和备份可能包含订阅令牌、种子及私密地址，密码文件要另行妥善保管。不要只复制运行中的 `autoanime.db`。

升级时核对校验值，替换程序（systemd 版替换 `/opt/autoanime/autoanime`，容器版替换 `dist/` 下的程序并重新 `up -d --build`）。保持原目录和 UID/GID，按原方式启动；systemd 用 `sudo systemctl start autoanime.service`。恢复时用同一份停机备份还原两个目录及权限，必要时一并退回旧程序。重启后校验下载分片可能需要时间。

## 从源码构建

开发机使用 Go **1.27.3**、GNU Make、POSIX shell 和 `sha256sum` 或 `shasum`。第一次构建需能获取 `go.mod` / `go.sum` 中的依赖。在仓库根目录执行：

```sh
make test
make release
# 在具备 sha256sum 的构建机上验证两个 Linux 文件：
(cd dist && sha256sum -c SHA256SUMS)
```

- `make release` 先用 `GOOS=js GOARCH=wasm CGO_ENABLED=0` 编译 `./cmd/client`，用 Go 标准库确定性压缩，连同当前工具链的 `lib/wasm/wasm_exec.js` 写入 `internal/web/dist/`。再编译 `./cmd/server`，将页面与资源嵌入两个 Linux 静态可执行文件，生成 `dist/SHA256SUMS`。只需一个架构时可用 `make linux-amd64` 或 `make linux-arm64`，不生成双架构校验清单。
- `make web` 只生成 `app.wasm.gz` 和 `wasm_exec.js`。干净源码直接 `CGO_ENABLED=0 go build ./cmd/server` **不会**生成网页客户端；改动 UI 后请重新打包。`make clean` 清除以上构建产物，不清理运行数据。
- `make macos` 可选生成 `dist/autoanime-client-darwin-arm64`（Apple 芯片）和 `dist/autoanime-client-darwin-amd64`（Intel）。这是客户端可执行文件，不是公证过的 `.app`，不运行下载引擎。在「连接设置」填写服务地址和密码，或使用 `AUTOANIME_SERVER`、`AUTOANIME_PASSWORD`。走上面的 SSH 隧道时地址填 `http://127.0.0.1:17890`。

构建关闭 CGO，使用只读模块、`-trimpath` 并移除 VCS 信息和链接器构建 ID；客户端禁用 MyGo 检查器。比较两次构建时请固定源码、工具链和编译环境，在干净目录构建。`SHA256SUMS` 用于校验传输，不是发布者签名。
