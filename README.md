# AutoAnime

AutoAnime 是单文件 RSS 追番服务，内置 BT 引擎、SQLite、HTTP API 和 MyGo 网页界面（WebAssembly）。**只用浏览器管理时，下载一个服务端就够了**，不需要 Go、Node.js、qBittorrent 或 Docker。

从「新番日历」看当季放送表，按番名、字幕组、清晰度和字幕版本订阅。单番模式可以按集补番、同集去重、显示缺集，并将下载完成的正片和外挂字幕整理到飞牛影视、Jellyfin、Emby 或 Plex 可扫描的媒体库目录。

## 下载与选包

### 飞牛 fnOS：应用中心手动安装

在 [最新 Release](https://github.com/YoisakiKnd/AutoAnime/releases/latest) 按 **NAS 的处理器** 下载一个 `.fpk`。不需要解压，不要选 GitHub 自动生成的 Source code 压缩包。

| NAS 架构 | 直接下载 |
| --- | --- |
| Intel / AMD（x86_64） | [AutoAnime-fnOS-amd64.fpk](https://github.com/YoisakiKnd/AutoAnime/releases/latest/download/AutoAnime-fnOS-amd64.fpk) |
| ARM64（aarch64） | [AutoAnime-fnOS-arm64.fpk](https://github.com/YoisakiKnd/AutoAnime/releases/latest/download/AutoAnime-fnOS-arm64.fpk) |

1. 这是**第三方未签名包**，不是飞牛商店上架版。请核对来源及同版本的 [SHA256SUMS](https://github.com/YoisakiKnd/AutoAnime/releases/latest/download/SHA256SUMS)。系统可能提示应用未经验证。
2. 用管理员账号打开 **应用中心 → 手动安装**，选择 `.fpk` 和存储空间。设置独立的管理密码（16–128 位可见半角字符，不含空格），不要复用 NAS 密码。
3. 启动应用，点击飞牛桌面的 AutoAnime 图标或打开 `http://NAS内网地址:7890/`，用 **`admin`** 和刚设置的密码登录。可在应用设置中修改密码，修改后重启应用。
4. 应用使用专用账户运行，下载在共享目录 `AutoAnime/downloads`。单番开启整理后，副本写入 `AutoAnime/媒体库`，只需给飞牛影视这个目录的读取权限。不要给其他用户下载目录的写权限。

FPK 监听所有 IPv4 接口的 TCP 7890，使用 HTTP Basic 认证，**只允许可信内网访问**，不要将这个端口映射到公网。若端口已被占用，请先停止冲突的实例。启动失败可查看 `/var/apps/autoanime/var/autoanime.log`。

**升级**：先在应用中心停止应用，备份 `/var/apps/autoanime/var/data`、共享目录和应用设置，再手动安装同架构的新版 `.fpk`，不要先卸载。程序与数据分开存放。旧 ZIP / 命令行 / Docker 不是应用中心安装，**不会自动导入**其数据；不要让两个实例同时操作同一目录。

### 其他平台与手动部署

在 [GitHub Releases](https://github.com/YoisakiKnd/AutoAnime/releases) 按运行程序的设备选文件：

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

## 可选：通过 SSH 运行 Linux 单文件（非 FPK）

### 1. 选包和目录

通过 SSH 登录 NAS，执行 `uname -m`，按 **NAS** 而不是下载电脑的架构选文件。只有源码时，在开发机上按文末步骤构建。

| `uname -m` | 复制到 NAS 的文件 |
| --- | --- |
| `x86_64` | `dist/autoanime-linux-amd64` |
| `aarch64` / `arm64` | `dist/autoanime-linux-arm64` |

用 `sha256sum 文件名` 与同一 Release 的 `SHA256SUMS` 中对应行核对。表中的 `dist/` 是从源码构建时的输出目录，直接下载时只有文件名。将文件改名为 `autoanime`，放在 NAS **本地持久卷**的独立目录中。请使用普通用户；在飞牛中给此用户该目录的读写和执行权限，不要用 root 或 `chmod 777`。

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

## 追番工作台

- **追番首页**：查看在追番剧、下载速度、最近任务和需要关注的缺集或同步错误。点数字卡片进入对应列表。没有订阅和任务时，首页会让 NAS 从蜜柑读取当日公开放送表和封面；不创建订阅，不下载种子，读取失败也能手动添加 RSS。
- **我的订阅**：可以按番名、字幕组和状态筛选，右上角切换海报墙或列表。点海报打开详情，查看进度、最近任务和筛选规则，可选集、同步、停用或删除。没有封面的旧订阅默认用列表展示。
- **桌面与手机**：桌面用顶栏搜索，编辑时左侧修改规则、右侧选集，两边可独立滚动。手机用底部导航；编辑时在「订阅设置 / 选集预览」间切换，底部固定保存操作。顶栏月亮 / 太阳切换深浅主题，只在当前客户端保存外观偏好，不保存 NAS 密码。

## 系统设置

桌面端和网页点左下角「设置」，手机点顶栏的调节图标。设置保存到当前 NAS，服务重启后仍生效。

- **订阅默认值**：设置字幕类型、语言、分辨率和默认包含 / 排除正则。仅填入之后新建的订阅，不改旧订阅。要限制已经在追的番，请打开「我的订阅 → 选集 / 编辑」，单独改规则并保存。
- **同步与下载**：检查间隔 1–1440 分钟，并发下载数 1–32。保存后生效，留空跟随服务启动参数 `--interval` 和 `--max-active`。调低并发不会打断正在下载的任务，等待空位后再启动下一个。点「恢复默认」后还要保存才生效。
- **存储与外观**：可查看实际下载和整理路径，路径由服务端启动参数指定，网页不能改写 NAS 路径。深浅色偏好只在本设备生效。原生客户端也可在这里切换 NAS。

## 添加第一个订阅

**只想追某个组的简体内嵌？** 选番 → 找到那个字幕组 →「查看发布」→ 字幕类型选「内嵌」、语言选「简」→ 看「匹配 / 已过滤」→ 保持「只追新 · 本次 0 条」→ 创建订阅。不要选「全部字幕组」，也不要勾补番。之后只有该组 RSS 中符合规则的新内容才会入队。

1. **先看发布**：从新番日历或蜜柑搜索选择季度，点字幕组旁的「查看发布」，自动读取该组 RSS。可以查看全部标题、来源标示的时间和估算大小、匹配数量和过滤原因。点「查看文件」才会重新核对源并读取单条 `.torrent` 元信息，列出实际文件名和大小，不启动 BT、不下载正片。关键词和手动 RSS 仍可用，填好后点「预览匹配」。只使用可信且有权下载的内容。
2. **选版本**：「内嵌」是硬字幕，「内封」是容器内独立字幕轨，「外挂」是外部字幕文件。指定一种时，未标注、混合标注的发布不会自动放行，不能只凭 MP4 / MKV 判断。语言选「简」或「繁」也接受简繁双版本；「简繁」要求两者都有。类似 `[CHT][简体内嵌]` 的冲突标记不匹配指定语言。还可以选 720p / 1080p / 2160p，或用不区分大小写的 Go 正则（如包含 `HEVC|x265`、排除 `预告|合集`）。所有条件需同时满足。**自动筛选依据标题，无法验证画面或音视频轨道**。「按此版本」只套用识别出的清晰度、语言、字幕类型，不选择补番。
3. **校对集号**：蜜柑单番默认启用「单番追踪」。检查季数并点「预览匹配」，核对 `S02E03`、`第 3 话`、`[03v2]`、`- 03` 等标题的识别结果。若第二季从第 29 集连续编号，偏移填 `-28`，起止集填 `1` 和 `12` 即只追源中的 29–40 集。优先选定一个字幕组，以免混用跨季总集号和当季编号。普通多番源、合集、特典、剧场版或无法识别集号时，请关闭单番追踪。
4. **默认只追新**：创建或编辑保存时以当前匹配项为基线，已有任务不变。单番模式按「订阅 + 季 + 偏移后的集号」去重，已建立基线的集不会因其他组再发而自动下载。同一集有多个版本时，自动取 RSS 顺序中首个匹配版本，不自动洗版。普通模式不合并集号。两种模式都做全局 GUID 和 infohash 去重。
5. **按需补番**：「我的订阅 → 选集 / 编辑 → 预览匹配」，点「选这条」后保存，只补选中的发布；同集改选会替换上一次选择。勾「补下已有匹配项」会标出「将补下」的条目，最多 512 条，批量保存需要再次确认。修改筛选会清空选择。保存时重新读取 RSS，只补预览中确认过的版本，新增发布不会跟着补；已失效的选择需重新预览。缺集提示仅根据当前季已有任务计算，不扫描磁盘。
6. 可同步、停用、编辑或删除订阅。停用不会暂停已有下载，删除也不会清理任务和文件。已排队的任务沿用入队时的规则，不会因修改订阅而换季或改名。

### 下载后自动整理（可选）

在单番追踪中勾选「下载后复制到媒体库」，填写不含季号和字幕组的番名。默认在 `--downloads` 下新建 `媒体库`；也可在启动命令中加 `--library /vol1/AutoAnime/Library` 指向独立目录。媒体服务器只需扫描这个目录，不要扫描整个 BT 下载目录。务必给运行账号写权限、媒体服务账号只读权限；systemd 示例默认使用私有权限，跨账号读取时请配置相应 ACL。

```text
媒体库/星海/Season 02/星海 - S02E03.mkv
媒体库/星海/Season 02/星海 - S02E03.zh-Hans.ass
```

- **默认关闭，开启后需要额外一份空间**。内置 BT 完成校验后才复制，保留原始文件以便重启校验，不改名、不移动、不硬链接下载原件。目标目录需支持本地硬链接，以便将独立临时副本无覆盖地发布为成品。
- 仅整理恰好含一个视频（MKV、MP4、M4V、AVI、WebM、TS）的种子，附带同目录同主名的 ASS、SSA、SRT、VTT 字幕，可识别 `.chs`、`.cht`、`.zh-CN`、`.zh-TW`、`.ja`、`.en` 等后缀。多视频、路径冲突或空间不足会在任务卡单独提示；原下载仍保留。修复后点「重试整理」，不会覆盖内容不同的同名文件。

### 边界与排错

- 搜索、放送表和封面由服务端访问 `mikanani.me`，关键词会发送给蜜柑。依赖其公开页面结构，搜索最多显示 100 个结果，日历最多读取 256 部，默认选东八区当天。放送日不代表字幕组发布时间。若字幕组列表不可用，可选「全部字幕组」后用包含正则筛选。若 NAS 无法打开蜜柑，检查 NAS 的 DNS 和网络。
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

**首次启动 v0.2.0 会自动将 v1 / v2 数据库升级到 v3**，保留订阅、基线和已有下载，旧订阅不会自动开启字幕类型限制、单番追踪或整理。更改订阅规则后，不再重试不符合新规则且尚未入队的旧种子请求。旧服务端不能打开 v3 数据库；请先备份，回退时须同时恢复旧数据库。浏览器界面随服务端更新，原生客户端请同步更换，以免旧客户端编辑时丢失新规则。若使用了独立 `--library`，另行备份媒体库。

**先停机再备份**：前台按 Ctrl+C，systemd 用 `sudo systemctl stop autoanime.service`，Compose 用上面的 `down`。等待服务退出后，一起备份完整的 `data`、`downloads` 和启动配置。数据库和备份可能包含订阅令牌、种子及私密地址，密码文件要另行妥善保管。不要只复制运行中的 `autoanime.db`。

升级时核对校验值，替换程序（systemd 版替换 `/opt/autoanime/autoanime`，容器版替换 `dist/` 下的程序并重新 `up -d --build`）。保持原目录和 UID/GID，按原方式启动；systemd 用 `sudo systemctl start autoanime.service`。恢复时用同一份停机备份还原两个目录及权限，必要时一并退回旧程序。重启后校验下载分片可能需要时间。

## 从源码构建

在 Linux、macOS 或 WSL 下使用 Go **1.27.3**、GNU Make、Bash 和 `sha256sum` 或 `shasum`。首次构建需能获取 `go.mod` / `go.sum` 中的依赖。打包脚本用 `curl` 下载飞牛官方 `fnpack` 1.2.3，校验固定的 SHA256 后在临时目录运行，不安装到系统。可用 `FNPACK=/绝对路径/fnpack` 指定本地工具（例如已导入开发者证书的签名版）。

```sh
make test
make -j2 release VERSION=0.1.0
(cd dist && sha256sum -c SHA256SUMS)  # macOS 可用 shasum -a 256 -c SHA256SUMS
```

- `make release` 生成全部 12 个程序、两份 `dist/AutoAnime-fnOS-*.fpk` 和 `dist/SHA256SUMS`。`make fnos VERSION=0.1.0` 仅构建两份飞牛包及对应的 Linux 服务端。未指定版本时包内版本为 `0.0.0-dev`。
- `VERSION=0.1.0 bash scripts/check-fnos.sh` 解包比对两种架构的服务端、入口、向导、权限和版本（需要 `jq`）。在 Linux 上还会启动本机架构的服务验证鉴权、网页和正常停止，需空闲的 7890 端口及 `openssl`、`curl`、`flock`。
- `make servers` / `make clients` 分别构建所有服务端或所有桌面客户端。单独构建用 `make server-系统-架构` 或 `make client-系统-架构`，如 `make server-linux-arm64`、`make client-windows-amd64`。保留 `make linux-amd64`、`make linux-arm64` 和 `make macos`（两个 Mac 客户端）。
- 服务端目标先用 `make web` 构建并压缩 MyGo WASM，连同 Go 工具链的 `wasm_exec.js` 嵌入程序。干净源码直接 `go build ./cmd/server` 不会生成网页界面。`make clean` 仅清理生成物，不删除运行数据。

## GitHub Actions 发布

在 [Actions → Release](https://github.com/YoisakiKnd/AutoAnime/actions/workflows/release.yml) 选择 **Run workflow** 可试构建，下载 `AutoAnime` 构建产物（保留 7 天），不会创建版本。工作流从 `go.mod` 读取 Go 版本，在 Linux、Windows 和 macOS 上运行测试和 `go vet`，并在 Linux 上以 `CGO_ENABLED=0` 交叉编译、校验所有文件。

正式发布时从已推送的目标提交创建并推送一个新标签（版本号仅为示例）：

```sh
git tag -a v0.1.0 -m "AutoAnime v0.1.0"
git push origin v0.1.0
```

推送 `v主版本.次版本.修订号` 标签后，工作流从标签写入 FPK 版本号，并分别在 x86_64 和 ARM64 Linux 上解包、启动并检查服务。全部测试通过后才会创建 GitHub Release，附带两份 FPK、12 个跨平台程序和 `SHA256SUMS`。带后缀的标签如 `v0.1.0-rc.1` 标记为预发布。仅发布任务有仓库写权限，不需要额外配置个人令牌。已有 Release 不会被覆盖。
