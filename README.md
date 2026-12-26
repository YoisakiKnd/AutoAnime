# AutoAnime

AutoAnime 是单文件 RSS 追番服务，内置 BT 引擎、SQLite、HTTP API 和 MyGo 网页界面（WebAssembly）。**只用浏览器管理时，下载一个服务端就够了**，不需要 Go、Node.js、qBittorrent 或 Docker。

## 下载与选包

前往 [GitHub Releases](https://github.com/YoisakiKnd/AutoAnime/releases) 下载。**飞牛 NAS 推荐 `AutoAnime-fnOS.zip`**，含两种 Linux 服务端、校验清单和部署配置，解压后按下节操作。其他平台按运行程序的设备选文件：

| 系统与架构 | 服务端（下载 + 浏览器管理） | 桌面客户端（连接已运行的服务） |
| --- | --- | --- |
| Windows x64 | `autoanime-windows-amd64.exe` | `autoanime-client-windows-amd64.exe` |
| Windows ARM64 | `autoanime-windows-arm64.exe` | `autoanime-client-windows-arm64.exe` |
| macOS Apple 芯片 | `autoanime-darwin-arm64` | `autoanime-client-darwin-arm64` |
| macOS Intel | `autoanime-darwin-amd64` | `autoanime-client-darwin-amd64` |
| Linux x86_64 | `autoanime-linux-amd64` | `autoanime-client-linux-amd64` |
| Linux aarch64 | `autoanime-linux-arm64` | `autoanime-client-linux-arm64` |

- **本机使用**：将服务端放入独立、仅自己可写的目录。在该目录打开终端，Windows PowerShell 运行 `./autoanime-windows-amd64.exe serve`；macOS / Linux 先 `chmod +x 文件名`，再运行 `./文件名 serve`。替换为实际文件名，在浏览器打开 `http://127.0.0.1:7890/`。默认在当前目录创建 `data/` 和 `downloads/`；Windows 使用目录继承的 ACL。
- **远程管理**：在 NAS 上启动服务，在电脑上运行 `autoanime-client-…`，打开「连接设置」填写地址和密码，或设置 `AUTOANIME_SERVER`、`AUTOANIME_PASSWORD`。文件下载到服务端，不在客户端。若通过下文 SSH 隧道连接，地址填 `http://127.0.0.1:17890`。
- **桌面要求**：MyGo 原生界面支持 Windows 10/11、macOS 12+、带 GTK 3 的 Linux 桌面。Linux 无图形环境只运行服务端即可。macOS 提供命令行可执行文件而非已公证的 `.app`，Windows 也未做发布者签名。
- **校验**：从同一 Release 下载 `SHA256SUMS`，用 `sha256sum 文件名`、macOS 的 `shasum -a 256 文件名` 或 PowerShell 的 `Get-FileHash 文件名 -Algorithm SHA256` 对照相应行。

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

1. **蜜柑搜索**：打开「蜜柑搜索」或「新建订阅 → 按番名搜索」，输入番名，选对季度后点「全部字幕组」，或点「选字幕组 → 选用」。也可选「按关键词订阅」，追踪蜜柑搜索结果（可能跨季度或匹配到其他番剧）。系统只会填好名称和 RSS 地址，确认创建前不会下载。已有链接时，直接在「新建订阅」填写蜜柑、ACG.RIP 等来源的 RSS 地址即可。只使用可信且有权下载的内容。
2. 包含和排除按标题匹配，不区分大小写，使用 Go 正则。例如包含 `1080p|2160p`，排除 `预告|合集`；留空不限制。先预览，确认筛选范围。
3. 默认把首次获取到的匹配条目作为基线，**只下载以后出现的新条目**。若要下载当前 RSS 中已有的匹配项，创建时开启补旧；它不是站点历史全集，注意磁盘余量。
4. 可手动同步、停用或删除订阅。停用不会暂停已有任务，删除订阅也不会清理下载。任务可暂停、继续或重试；同一 infohash 跨订阅去重。

### 边界与排错

- 搜索由服务端访问 `mikanani.me`，关键词会发送给蜜柑。依赖其公开页面结构，最多显示 100 个结果。若字幕组列表不可用，可选「全部字幕组」后用包含正则筛选。若 NAS 无法打开蜜柑，检查 NAS 的 DNS 和网络。
- 订阅支持 HTTP(S) RSS 和可获取的 BT v1 种子文件，不支持磁力链接、纯 v2 种子或把普通网页当作 RSS。每次最多解析 4096 条 RSS 条目。URL 不支持内嵌用户名密码。RSS 和种子响应各限 4 MiB，最多 5 次重定向，请求超时 25 秒。默认不通过环境代理抓取。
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

在 Linux、macOS 或 WSL 下使用 Go **1.27.3**、GNU Make、POSIX shell 和 `sha256sum` 或 `shasum`。打包飞牛版还需要 `zip`。首次构建需能获取 `go.mod` / `go.sum` 中的依赖。

```sh
make test
make -j2 release
(cd dist && sha256sum -c SHA256SUMS)  # macOS 可用 shasum -a 256 -c SHA256SUMS
```

- `make release` 生成全部 12 个程序、`dist/AutoAnime-fnOS.zip` 和 `dist/SHA256SUMS`。飞牛包自带的校验清单仅包含两个 Linux 服务端。`make fnos` 仅构建飞牛包及其两个程序。
- `make servers` / `make clients` 分别构建所有服务端或所有桌面客户端。单独构建用 `make server-系统-架构` 或 `make client-系统-架构`，如 `make server-linux-arm64`、`make client-windows-amd64`。保留 `make linux-amd64`、`make linux-arm64` 和 `make macos`（两个 Mac 客户端）。
- 服务端目标先用 `make web` 构建并压缩 MyGo WASM，连同 Go 工具链的 `wasm_exec.js` 嵌入程序。干净源码直接 `go build ./cmd/server` 不会生成网页界面。`make clean` 仅清理生成物，不删除运行数据。

## GitHub Actions 发布

在 [Actions → Release](https://github.com/YoisakiKnd/AutoAnime/actions/workflows/release.yml) 选择 **Run workflow** 可试构建，下载 `AutoAnime` 构建产物（保留 7 天），不会创建版本。工作流从 `go.mod` 读取 Go 版本，在 Linux、Windows 和 macOS 上运行测试和 `go vet`，并在 Linux 上以 `CGO_ENABLED=0` 交叉编译、校验所有文件。

正式发布时从已推送的目标提交创建并推送一个新标签（版本号仅为示例）：

```sh
git tag -a v0.1.0 -m "AutoAnime v0.1.0"
git push origin v0.1.0
```

推送 `v主版本.次版本.修订号` 标签后，只有测试和打包都通过才会创建 GitHub Release。带后缀的标签如 `v0.1.0-rc.1` 标记为预发布。仅发布任务有仓库写权限，不需要额外配置个人令牌。已有 Release 不会被覆盖。
