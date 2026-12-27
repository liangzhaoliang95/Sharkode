# Sharkode 自建部署

## 本地构建并推送

在仓库根目录进入 deploy。先检查 [endpoint.json](endpoint.json)，将 port 设为 SLB 实际公网 HTTPS 端口。若使用 18080，修改 port 即可，stun_port 仍为 10443。下文转发示例按当前 10443 编写。可选 ddns 字段指定独立的 TURN 域名，默认与 host 相同。

```bash
cd deploy
docker login docker.geekz.cn:81
bash package-backend.sh v1
```

脚本会重新生成 ../build/self-host-src，覆盖该副本中的临时改动，然后通过 Buildx 推送 sharkode-core（Cloud 和 STUN 共用）及 sharkode-relay。每次发布换新标签。默认目标为 Linux amd64，若服务器 uname -m 显示 aarch64，改用 `PLATFORM=linux/arm64 bash package-backend.sh v1`。Web 静态资源、管理员脚本和公网端点已包含在镜像中。修改 endpoint.json 后重新发布，并同步更新客户端。

首次部署时，把下面的账号和地址换成服务器 SSH 信息。服务器无需源码、Git 或构建工具。

```bash
ssh root@1panel 'mkdir -p ~/sharkode'
scp docker-compose.yaml .env root@1panel:~/sharkode/
```

## 1. 转发规则

假设路由器公网地址由 DDNS 更新到 sharkode.geekz.cn，SLB 内网地址 192.168.1.10，Docker 服务器内网地址 192.168.1.20。下面两个内网地址请换成实际值。

| 公网入口 | 路由器转发目标 | 后续处理 |
|---|---|---|
| TCP 10443 | SLB 的 HTTPS 10443 | SLB 持有证书，HTTP 回源到 192.168.1.20:48700 |
| UDP 10443 | 192.168.1.20:10443 | STUN，直接转发，不经过 HTTP 代理 |
| TCP 和 UDP 3478 | 192.168.1.20:3478 | TURN 监听 |
| UDP 49160–49260 | 192.168.1.20:49160–49260 | TURN 媒体，逐端口保持原端口号 |

宿主机需要监听 UDP 10443，无需监听 TCP 10443 或 443。Cloud 监听所有 IPv4 网卡的 HTTP 48700（业务）和 48701（管理）。是否发布由 SLB 决定。host 网络下，能直达宿主机的设备也能访问这两个端口，请按需用防火墙限制明文回源。

SLB 使用 sharkode.geekz.cn:10443 终止 HTTPS，转发至 HTTP 48700。保留路径、查询参数及 Authorization，启用 HTTP/1.1 WebSocket，覆盖 X-Real-IP，空闲超时建议 300 秒。健康检查 GET /health 应返回 204。同机 SLB 请在转发前阻止 /v1/private-relay/enroll，该接口留给本机 Relay。独立管理入口可按需配置 HTTPS 回源至 48701，保留 /manage/ 和根路径静态资源，Host 传 sharkode.geekz.cn 或服务器内网 IP:48701。管理会话使用 Secure Cookie，请通过 HTTPS 登录。

## 2. 在 Linux 服务器配置及启动

```bash
cd ~/sharkode
docker login docker.geekz.cn:81
cp -n compose.env.example .env
chmod 600 .env
nano .env
```

将 IMAGE_TAG 设为本地推送的版本。需要验证码时，先按第 3 节填写 SMTP 参数并保存授权码，再启动容器。RELAY_BIND_IPV4 填宿主机内网地址。SLB_SOURCE 可选，填可信回源 IPv4 或 CIDR，仅用于识别真实客户端 IP，留空时使用连接来源。旧 SLB_BIND_IP 不再使用。

```ini
SLB_SOURCE=192.168.1.10
RELAY_BIND_IPV4=192.168.1.20
SHARKODE_RELAY_KBPS=0
```

部署前确认服务器执行 getent ahostsv4 sharkode.geekz.cn 返回路由器当前公网 IPv4。只保留一个有效 A 记录。若域名指向外部 SLB 的独立 VIP，另设一个直指路由器的 DDNS 域名，并在 endpoint.json 添加 ddns 字段后重新生成，HTTPS 仍用原域名。内网访问公网地址需要 NAT 回环或适当的分流解析，Relay 容器必须能查到公网记录。

```bash
docker compose config -q
docker compose pull
docker compose run --rm --no-deps cloud python3 /opt/init-admin.py owner
docker compose up -d --wait cloud stun
curl -fsS -o /dev/null -w '%{http_code}\\n' https://sharkode.geekz.cn:10443/health
```

管理员只初始化一次。最后一条最好从外网执行。未发布后台 HTTPS 时，可选 SSH 转发访问后台：

```bash
ssh -N -L 127.0.0.1:48701:127.0.0.1:48701 your-user@192.168.1.20
```

在支持 localhost 安全 Cookie 的浏览器中访问 http://localhost:48701/manage/ 。普通内网 HTTP 可打开登录页，但浏览器可能拒绝保存 Secure Cookie。如需验证码注册，请跳过手动创建账号，直接执行第 3 节。普通密码登录需在后台开启邮箱登录，之后用 Bash 创建账号：

```bash
read -rs -p '手机密码：' pass
printf '\\n'
printf '%s\\n' "$pass" | docker compose exec -T cloud cloud add-user me@example.com
unset pass
```

替换小写邮箱，密码至少 12 字节。Apple 登录和推送的可选变量见 [compose.env.example](compose.env.example)，在 .env 填写，私钥放在 keys/，容器路径为 /run/keys/。iOS 和 macOS 业务入口以 endpoint.json 为准，重新签名安装后登录并重新配对。旧版保存的账号端口不会自动改写。

## 3. 邮箱验证码

在当前目录 .env 设置 SMTP_HOST（纯主机名）、SMTP_PORT（465 隐式 TLS 或 587 STARTTLS）、SMTP_USER（登录名）、SMTP_FROM（获准发信的完整邮箱地址，留空沿用登录名）。需要服务商支持 SMTP AUTH PLAIN。直接在服务器 .env 中填写 SMTP_PASSWORD，建议使用单引号避免 $ 被解析。授权码会出现在容器环境中，请限制 Docker 访问权限，勿分享 docker compose config 的完整输出。

```dotenv
SMTP_HOST=smtp.example.org
SMTP_PORT=465
SMTP_USER=sender@example.org
SMTP_PASSWORD='替换为邮箱授权码'
SMTP_FROM=
```

旧版迁移时，先将原授权码填入 .env，同步新版 Compose 并使用新版本镜像。确认收信后再清理旧密码文件。

仅修改 .env 用 docker compose up -d --force-recreate cloud。进入后台开启邮箱登录。用自己尚未注册的邮箱替换下方示例，在服务器上执行：

```bash
curl -i -H 'Content-Type: application/json' -d '{"email":"me@example.com","purpose":"register","language":"zh-CN"}' http://127.0.0.1:48700/v1/email/code
```

202 表示请求已受理，检查收件箱和垃圾邮件。已存在账号不会重复发注册验证码。503 email_login_disabled 查后台开关，503 mail_unavailable 查参数、授权码、出站网络与发件地址授权。429 请等待后再试。验证码注册不要预先对同一邮箱运行 add-user。

## 4. 首次绑定 TURN

```bash
docker compose run --rm relay setup
docker compose up -d --wait relay
docker compose ps
```

使用终端生成的二维码或 24 位码，5 分钟内在手机「设置 → 连接与画质 → 私有中转」绑定。不要用手机内的一键安装脚本，此方案不发布 /relay.sh。码过期或旧部署缺少节点 ID 文件时，执行 docker compose run --rm relay rotate，再重启 relay 并重新绑定。rotate 会更换密钥。手机切换蜂窝网络，选「仅私有中转」实测，再恢复「优先直连」。若内网 Mac 无法回访公网 TURN，请在路由器启用 NAT 回环。可开启网关画面中转兜底。

## 5. 动态 IP 与运维

路由器或已有 DDNS 程序负责更新 DNS，Compose 不修改 DNS。Relay 约每 60 秒解析一次，解析到新公网 IPv4 后更新 coturn 映射并由 Docker 自动重启，Cloud 通过共享卷读取对应节点的新地址。节点 ID 和密钥不变。切换期间已有会话可能中断，等待 DNS 缓存过期及服务恢复后重连。运行中解析失败会保留旧映射。不要在 .env 固定公网 IP。

日常启动 docker compose up -d。修改 .env 后用 docker compose up -d --force-recreate。查看 docker compose logs --tail 80 cloud relay stun。备份 cloud-data、relay-data、node-address 三个卷及 .env，勿用 down -v。启用 Apple 功能时同时备份 keys/。升级前先备份，在本地推送新版本，服务器修改 .env 的 IMAGE_TAG 后执行 `docker compose pull && docker compose up -d --wait`。该方案只提供核心 API 和中转，网站、邀请页面、更新包和 Pilot 独立语音需另行托管。

## 6. Apple 登录、推送与打包

### Apple 登录和 APNs

在 Apple 开发者后台为手机 App ID 启用 Sign in with Apple，Xcode 使用同一团队。先取消 docker-compose.yaml 中 `- ./keys:/run/keys:ro` 的注释并创建 keys 目录。将登录密钥和推送密钥分别保存为 keys/siwa.p8 和 keys/apns.p8，确保 UID 10002 可读。按需在 .env 中取消对应配置的注释。SHARKODE_APPLE_AUDIENCE 填手机 App 的 Bundle ID，TEAM 和 KID 分别填开发者团队 ID 和相应密钥 ID。修改后执行 `docker compose up -d --force-recreate cloud`。

在 Mac 的 deploy 目录执行以下命令，在 Xcode 中配置签名后安装。

```bash
python3 prepare.py
cd ../build/self-host-src
bash Tools/build-peer.sh
python3 Tools/apple-project.py
open PulseLink.xcodeproj
```

## 7. 日志和排错

服务器在 .env 设置 `LOG_LEVEL=info`。Cloud、STUN 和 Relay 管理进程共用一个阈值，默认 LOG_FORMAT=pretty，按北京时间对齐显示。设置 LOG_FORMAT=json 可保留结构化日志。支持 debug、info、warn、error，默认 info。无效值回退到 info 并输出警告。首次升级需本地构建推送新标签，服务器同步 docker-compose.yaml 并修改 IMAGE_TAG。已有 .env 请保留。

```bash
cd ~/sharkode
docker compose pull
docker compose up -d --wait cloud stun
# 已初始化私有中转时再执行下一条
docker compose up -d --wait relay
docker compose logs --no-log-prefix --since 10m -f cloud
```

以后只调整 LOG_LEVEL 或 LOG_FORMAT，执行上述 up 命令即可，无需重新打包。重建 Cloud 会使管理后台会话失效。查看全部服务用 `docker compose logs --tail 100 -f`。

- info 记录启动、HTTP 方法、路由、状态码和耗时。会员和邮箱验证码接口会显示已知操作名，其他动态参数保留模板。长连接在处理结束时记录。成功的健康检查、SMTP 接受邮件、STUN 请求统计和 DDNS 检查仅在 debug 输出。
- warn 包括 HTTP 4xx、DDNS 解析失败。error 包括 HTTP 5xx 和 SMTP 失败。遇到 503 时查看相邻的 smtp failed 或 mail unavailable 事件。stage=config 表示配置未就绪，auth 表示认证，recipient 表示收件人，accept 表示提交邮件。smtp_code=0 表示没有可提取的 SMTP 回复码。
- 新增访问日志不记录原始路径、查询参数、请求头和正文。SMTP 日志不记录邮箱、授权码、验证码或服务商返回的原文。交互式 setup 和 rotate 仍在终端显示绑定码，勿分享。coturn 自身输出不受此变量控制。
