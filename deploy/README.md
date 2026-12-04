# 发布源大侠的小站

项目的云端目录是 `/opt/zhangyuan-site`。Docker Compose 运行 Nginx、网站 API、内容服务、聊天服务、PostgreSQL、Redis 和 MinIO。MongoDB 用于旧版数据迁移。宿主机 Certbot 通过 webroot 验证域名，续期后通知 Nginx 容器重载证书。

## 发布新版本

在项目根目录更新 `version`，并在 `deploy/release-note.json` 填写相同的版本号、面向访客的标题和功能说明。提交本次代码并同步到云端 Git。生产探测通过后，激活脚本将本版本写入需求书架；重复激活保留原书架编号。发布完成后核验 `/chat/api/requirements?state=finished&version=<版本>` 和书架页面。开发机需要 Node.js 22、Go 1.24 或兼容版本、Python 和 boto3。以下命令从包含 `deploy/` 的 Git 仓库根目录执行。SSH 脚本使用本地部署环境文件和已登记的服务器主机密钥。

```sh
uv run --with boto3==1.44.17 python deploy/release.py
deploy/ssh root@47.113.218.74 "cd /opt/zhangyuan-site && bash activate.sh $(cat version)"
```

发布脚本构建网站和聊天前端，交叉编译网站 API、内容与聊天服务，按版本标记四个镜像，并在云端发布模型清单。脚本比对运行版本与新产物的 SHA-256 和权限，复用相同的后端二进制；Dockerfile 也一致时，直接为运行镜像添加新标签。若源文件在准备期间变化，会重新上传完整归档。激活脚本使用临时 HTTPS 端口验证首页、模型、内容和聊天，再切换生产入口。

首次迁移内容时，激活脚本暂停旧 API，备份 MongoDB，并对比文章、友链和留言的迁移前后响应。切换探测期间，Nginx 暂停内容与聊天写入及聊天 WebSocket 握手。正式开放写入后，回滚请使用同样连接 PostgreSQL 的发布版本。旧 MongoDB 数据卷及备份保留在云端。

## 博客书屋

独立内容服务保留 `/api/blog/`，通过 `CONTENT_DATABASE_URL` 连接 PostgreSQL。文章、友链、访客留言、回复、点赞、浏览和后台会话存入 `website_content`。管理员继续使用 `/admin/` 和原有账号配置。

本地启动内容服务时，在 `server/` 配置 `CONTENT_DATABASE_URL`、`BLOG_ADMIN_USERNAME` 和 `BLOG_ADMIN_PASSWORD_HASH` 后运行 `LISTEN_ADDR=:8081 go run ./cmd/content`。本地网站通过 `BLOG_API_PROXY_TARGET=http://127.0.0.1:8081 npm run dev` 连接内容服务。

## 聊天室

首页入口为 `/chat/`。聊天服务使用独立的 `website_chat` PostgreSQL 数据库，附件保存在 MinIO 私有桶 `comm-tcp`。Nginx 接管聊天 HTTPS 和 WebSocket。聊天语音和视频使用宿主机的 TCP 18085 和 UDP 18087，云安全组需要放行这两个端口才能从公网连通。

「给站长留言」入口为 `/chat/#feedback`。注册账号可提交私信并查看本次发送结果。管理员在后台查阅历史留言。留言保存在 `website_chat.webmaster_messages`（数据库内的 `public` 模式），随 PostgreSQL 备份。领取租约为 15 分钟。

收件凭证使用单独生成的随机值。将同一值保存在服务器发布目录的 `.env`（`WEBMASTER_INBOX_TOKEN`）与运行定时任务的本机 `~/.config/personal_hub/webmaster-inbox.token`，两个文件均限制为权限 600。凭证变更后需重建聊天容器。运行 `python3 deploy/webmaster_inbox.py collect` 会将一批留言保存到本机后确认收件。`pending` 列出待汇报留言，摘要在站长聊天中展示后，用 `delivered` 加已展示的整数编号标记完成。中断恢复时按聊天里已展示的编号对账。本机状态目录为 `~/.local/state/personal_hub/webmaster-inbox/`。

从旧 MongoDB 迁移时，先停止旧写入并备份数据库及 MinIO，原样复制对象键，再以 `DATABASE_URL`、`MONGO_URI` 和 `MONGO_DATABASE` 运行聊天镜像的 `migrate-mongo` 命令。只有旧 SQLite 的部署可以用 `migrate /旧数据目录`，同一份已经导入 MongoDB 的 SQLite 历史只迁移一次。数据库备份与附件清单应配套保留。

## 实时 AI 需求对话与开发交接

访客可以在小助理窗口切换普通对话和开发版。开发版直达地址为 `/chat/#development`。在开发版发送“提交需求 公开摘要”即可获得需求编号。发送“需求清单”可查看最近的公开需求，发送“查询进度 #编号”可查进度和实现结果。起点广场的 3D 需求书架可通过 `/#requirements` 打开。公开内容包括提交的摘要、编号、进度、交付版本和开发端填写的结果。点击书封会打开该需求的开发对话。提交人可以继续原对话，其他访客只带入公开摘要和结果。版本归档在生产探测通过后从同版本的 `requirement-history.sql` 补入，重复激活保留编号及讨论关联。实时 AI 关闭时，开发版仍可保存留言、提交需求和查询进度。普通与开发对话分别保存原文，两者和地图私聊共用本人的 AI 记忆。

站长在 `/admin/` 登录后，在同一浏览器的开发版聊天中发送“开始开发 #编号”即可批准该摘要作为开发范围。也可以在编号后空一格填写具体开发说明。确认后任务进入队列，开发端实际领取后显示“开发中”，验证完成并回传结果后显示“已实现”。后台原有的逐轮交接仍可用于私有开发事项。实时 AI 对话开关位于后台，首次部署默认关闭。

### 聊天记录和 AI 记忆

管理员可从 `/admin/?view=ai` 打开「聊天记录与 AI」。左侧按账号列出与小助理有过对话的用户，游客按浏览器身份区分。点击用户即可查看普通对话、开发对话和地图私聊的完整问答，较早记录可分页加载。每个会话都有可收藏的独立网址，打开时需要管理员登录。范围菜单还可查看地图频道、聊天室频道、用户私信和站长留言。地图归档保存升级时仍在库中的记录以及后续新消息。普通用户只看本次在线收发的消息，刷新、重连或切换频道时不补发历史。公开需求书架仍展示用户明确提交的公开摘要。

Go Harness 在每次私聊时读取当前对话的最近轮次，并按本轮问题从该身份在 PostgreSQL 中保存的其他已完成轮次检索相关片段。现有记录直接参与召回。地图公开问答使用原频道内已完成的公开 AI 问答。用户之间的私信和频道聊天仅作通信与后台查阅。两种模型共用上述记忆和云端 Obsidian 知识库，实时人数、位置使用本次快照。

### 切换小助理模型

在云服务器的 `/opt/zhangyuan-site/.env` 中修改 `DEEPSEEK_API_KEY`。填入有效 Key 即使用 DeepSeek 官方的 `deepseek-flash`，留空即使用现有的局域网模型。保存后在服务器运行以下命令，新请求即使用所选模型。

```sh
cd /opt/zhangyuan-site && docker compose up -d --no-deps chat
```

Key 仅由聊天后端读取。启用云端后，小助理把本轮提问、所需的对话历史及检索到的站点资料发送至 DeepSeek。两种模型都流式返回正文。云端鉴权或请求失败时会报错，清空 Key 并重新应用配置即可切回。详见 [DeepSeek API 文档](https://api-docs.deepseek.com/zh-cn/)。

局域网推理由局域网服务器 `192.168.2.7` 上的 Docker 容器 `zy-ai` 承担。它使用 RTX 5090 Laptop GPU、llama.cpp b12931 和 Qwen3-4B-Instruct-2507（Q4_K_M）。模型别名为 `site-requirements`，权重文件 SHA-256 为 `3605803b982cb64aead44f6c1b2ae36e3acdb41d8e46c8a94c6533bc4c67e597`。

在局域网主机的 `/home/amon/zy-ai` 目录执行 `docker compose ps` 查看模型和 FRP 客户端，执行 `curl -fsS http://127.0.0.1:18172/health` 检查推理服务。该目录保存 Compose 配置、模型权重、推理镜像构建目录和独立凭证。重建镜像时，将项目根目录的 `version` 写入该目录 `.env` 的 `SITE_VERSION`，然后执行 `docker compose up -d --build`。仓库中的部署模板位于 `deploy/zy-ai/`。

`zy-ai-frpc` 通过 STCP 连接云端既有的 `47.113.218.74:7000`。云端 `zy-ai-visitor.service` 在聊天 Docker 网络网关 `172.30.83.1:18172` 提供模型接口，云主机和聊天容器均可调用 `http://172.30.83.1:18172/v1/chat/completions`。调用使用 Bearer 认证，密钥来自云端 `/opt/zhangyuan-site/.env` 的 `AI_MODEL_API_KEY`。STCP 另用独立密钥，两端配置分别位于局域网主机的 `/home/amon/zy-ai/frpc.toml` 和云端的 `/etc/zy-ai/visitor.toml`。在云端执行 `systemctl status zy-ai-visitor` 和 `curl -fsS http://172.30.83.1:18172/health` 可检查整条链路。

本聊天的开发交接任务使用 `python3 deploy/development_inbox.py collect` 收取并保存开发说明，随后向服务器确认收件。执行 `take` 成功后开始开发，租约有效期两小时，工作超过一小时可用 `renew ID OWNER` 续租。中断恢复时按交接编号核对本聊天已有交付。

领取结果含 `requirement_id` 时，网站会显示该公开需求的开发进度。完成验证后执行 `finish ID OWNER --result '实际改动和验证结果'`。结果为 1 至 2000 字，所有访客均可阅读。公开任务完成时同时保存项目 `version`，如补报旧版本，使用 `--version 交付版本`。命令中的 `ID` 使用领取结果的交接编号 `id`，`OWNER` 使用本次租约凭据。脚本先将进度和结果一起保存到本机，网络恢复后由下一次 `collect` 按顺序补报。旧版私有交接仍使用 `finish ID OWNER`。普通留言使用独立队列和原有每小时任务。

## 多人地图

首页点击开始后进入公共地图频道，在左下角打开频道与语音面板可切换或创建频道。不同频道各自同步车辆、碰撞、在线人数和聊天记录。每个浏览器标签页获得一辆带随机车身色、轮胎色和游客编号的小车。同一地图最多容纳 256 辆车。Redis 按车辆位置筛选碰撞对象，访客离开或停止同步 12 秒后会移除车辆。驾驶时同步附近车辆的动态，左上角地图显示包含自己在内的在线人数。自己的位置用箭头标出，其他小车的标记与各自的车身同色，在小地图或展开的全览上点选标记即可查看游客名称。

同图访客可以在左下角查看带时间和游客名的消息。按 Enter 输入文字，按 Y 打开表情轮盘。进入或重连后接收当时起的新消息。

在地图频道输入 `/chat 问题`，同频道车手可以实时看到提问和源大侠的小助理的回答。后续公开提问可引用该频道以往的 AI 问答。地图公开提问和地图私聊每轮从频道身份接口获取快照，包括提问时的在线人数（含本人）及本人车辆坐标，再结合地标位置回答。公开提问不携带私聊历史。网站 API 通过 `MAP_ASSISTANT_URL` 调用聊天服务的内部推理入口。

小助理从 Obsidian 库 `tcp_comm/internal/chat/小站知识库/` 读取全站摘要、关键词和原文段落。用 Obsidian 的“打开本地仓库”选择这个文件夹，从《知识库首页》开始。主题、工作总结与站点资料直接编辑 Markdown；生产聊天容器只读挂载云端主库，笔记改动在随后提问时刷新，索引最多复用 30 秒。插图保存在库中，模型检索使用文字。运行 `python3 deploy/sync_public_knowledge.py` 可从公开接口刷新“公开资料”目录；该目录由脚本维护，访客回复作为引用材料。在线时文章、已批准的友链和需求仍以实时接口为准，离线使用标有日期的归档。地图人数和位置每轮从当前频道读取。

地图私聊和留言窗口沿用服务端私聊记忆。游客凭同一浏览器的 HttpOnly Cookie 续聊，密码账号可跨设备续聊，空密码账号按登录会话隔离。公开和私聊共用实时 AI 开关、模型并发额度及当前配置的模型。

每个地图频道可同时容纳 5 人实时通话。车友主动加入语音后可静音、退出，也可邀请其他地图频道的在线车友。对方接受后会进入邀请者的地图和通话。语音使用聊天服务现有的 WebRTC 端口，地图游客按标签页识别。

本地联调地图语音时，将聊天服务的 `MAP_IDENTITY_URL` 设为网站 API 的 `/api/world/identity` 完整地址，前端的 `MAP_VOICE_PROXY_TARGET` 指向聊天服务（默认 `http://127.0.0.1:18084`）。

本地启动网站 API 时，用 `DATABASE_URL` 指向网站 PostgreSQL，设置 `WORLD_REDIS_ADDR=127.0.0.1:6379` 启用共享地图。通过 Vite 的 `WORLD_API_PROXY_TARGET` 指向该 API，默认地址为 `http://127.0.0.1:8080`。在 `server/` 下将 `TEST_REDIS_ADDR` 和 `TEST_WORLD_DATABASE_URL` 指向测试实例，执行 `go test ./...` 可运行并发和历史消息集成测试。

## 存储

MinIO 的 `website/library/<SHA-256>` 保存全部模型、模型贴图、碰撞体和 Blender 项目。版本控制中的 `model-library.json` 固定这些文件的内容摘要。已有模型由 MinIO 在桶内复制到 `model-files/<版本>/models/…`，普通发布只需要资源清单。导入新的原图或模型时，将其放在本地素材目录，更新清单中的 SHA-256，新文件会在发布时校验并入库。

前端按区域把模型标识传给 `GET /api/releases/{version}/models?name=...`。Go API 按 PostgreSQL 发布记录查找对象，使用项目专用只读账号检查 MinIO 后签发一小时的下载链接。外链画板图片也通过这个接口下载。HTML、JS、CSS、音频及 Draco 解码器位于 `website/releases/<版本>/`。

PostgreSQL 使用独立卷，包含网站、内容和聊天数据库，各业务账号使用各自的数据库。公网由 Nginx 监听 80/443，MinIO 的 S3 管理入口绑定云服务器回环地址 19000，PostgreSQL 在 Docker 内网运行。

初始化存储前，云端需要 Docker Compose、`postgres:17-alpine`、`nginx:stable-alpine` 和 `zhangyuan-minio:RELEASE.2025-10-15T17-29-55Z` 镜像。MinIO 镜像由官方对应标签的源码交叉编译，在包含 Linux amd64 可执行文件 `minio` 的目录中使用 `Dockerfile.minio` 构建。将官方 MinIO Client 安装到云端发布目录的 `bin/mc`，并将 compose.yaml、init-model-reader.sh 和 init-storage.sh 放入同一目录后执行 `bash init-storage.sh`。它在权限为 600 的 .env 中创建随机凭据，并初始化专用数据库账号。

现有证书位于 `/etc/letsencrypt`。首次切换后执行 `bash certificate.sh` 安装续期配置，并可使用 `certbot renew --cert-name zhangyuan.click --dry-run` 验证。从容器迁回宿主机时，应同步还原 `renewal-before-container.conf`，并移除容器重载钩子。


## 云端主存储

完整项目位于云服务器 `/opt/personal_hub`，生产 Compose 和持久卷位于现有部署环境。Obsidian 主库为项目下的 `website/tcp_comm/internal/chat/小站知识库`。生产容器以只读方式挂载主库，网页端实时状态仍由频道数据提供。

云端的 `personal-hub-knowledge.timer` 每五分钟运行一次公开资料导出。用 `systemctl list-timers personal-hub-knowledge.timer` 查看下次刷新，用 `journalctl -u personal-hub-knowledge.service` 查看导出结果。更新导出逻辑只需同步项目中的脚本；更新 systemd 单元后需重新安装对应单元并执行 daemon-reload。

本机登录后，LaunchAgent `click.zhangyuan.personal-hub-editor-sync` 约每分钟用 Unison 双向同步项目文件和附件。机器离线时保留本机修改，重新连通后继续。两端同时改动同一文件时保留冲突，从 `~/.config/personal_hub/editor-sync/last-run.log` 查看详情。可执行 `~/.config/personal_hub/editor-sync/run` 立即核对。Git 提交通过私有 SSH 单独传入云端项目的 `refs/editor-backup/`；活动分支、依赖缓存、IDE 和 Obsidian 窗口状态各端独立。同步源代码只更新项目工作目录，生产程序仍通过版本化发布升级。

### 站长查阅功能说明的源码和测试

全站导览与聊天服务一起构建。发布或回滚时，小助理使用该版本的功能行为说明。其余知识库笔记和公开目录继续从云端刷新。

在生产主机上用以下命令查看**正在运行版本**的主题关联和对应文件快照。归档只保存在发布目录，站长通过 SSH 查阅。年度工作主题定位到网站的展示与跳转；年度项目内容以工作原文为准。

```sh
tag=$(docker inspect -f '{{.Config.Image}}' zhangyuan-chat-1)
archive="/opt/zhangyuan-site/releases/${tag##*:}/knowledge.zip"
unzip -p "$archive" index.json
unzip -p "$archive" tcp_comm/internal/chat/online_count_test.go
```

关联表在 `deploy/knowledge-topics.json`。修改功能时，核对对应导览的公开文字、实现文件与具名测试，运行相关测试后，用 `python3 deploy/knowledge_release.py --review '主题名称'` 更新该主题的指纹。运行 `python3 deploy/knowledge_release.py` 可检查整套关联。缺少主题、引用或已审核指纹不符会中止发布。站长定位信息应只写在关联表中。

### Gemini 评审交接与按日开发会话

Gemini 完成一条真实公开需求的评审后，在云端项目根目录将 JSON 从标准输入交给
`python3 website/deploy/submit_gemini_review.py`。输入含整数 `requirement_id`、
`decision`（`approve` 或 `reject`）、给访客的 `reply` 和通过项的开发 `brief`。
该命令只登记已完成的评审。通过项写入现有开发交接队列，来源为 `gemini`。
由其他系统直接入队时，同一事务需关联公开需求与交接，并标明 Gemini 来源。
普通留言、待评审项以及其他模型的评审结果均不会启动开发。

Mac 登录后由 LaunchAgent `click.zhangyuan.reviewed-development` 运行
`python3 deploy/reviewed_development.py`。通过鉴权的 HTTPS 事件流监听数据库提交通知。
接收器先将交接存入本机私有 SQLite，使用交接编号确认收件；重连后补收，并按首次接收的北京时间归入当天的 Codex 会话。
接收器串行执行任务，验证后回传结果和发布版本；需要人工处理的交接在当天的聊天中保留原因。
本机须登录 Codex，启动环境的 PATH 须包含 codex、项目工具链与系统 open 命令。
安装或更新本机接收服务可运行 `python3 deploy/install-reviewed-development.py`；
首次安装前需已配置本项目的私有收件令牌。状态库和日志位于
`~/.local/state/personal_hub/reviewed-development/`。
