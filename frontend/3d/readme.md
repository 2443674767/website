# 源大侠的小站 · 3D 前端开发说明

张源个人小站的 3D 驾驶场景使用 Three.js 渲染、Cannon.js 处理碰撞、Vite 提供开发服务。以下命令均在本文件所在的 `website/frontend/3d/` 目录执行。

## 本地启动

使用 Node.js 22。首次打开项目或锁文件变更后安装依赖，再启动前端。

```sh
npm ci
npm run dev
```

打开终端显示的本地地址，默认是 `http://localhost:5173/`。Vite 默认代理云端 API 和模型下载，本机只需启动前端，运行完整场景需要能访问云端。调试场景可在地址末尾加 `/#debug`，测试另一种车型可用 `/#cybertruck`。

联调已启动的本地 Go 后端时，使用 `API_PROXY_TARGET=http://127.0.0.1:8080 npm run dev`。这个变量只切换 `/api`，签名模型请求 `/website/` 仍由 Vite 转发至云端。代理配置见 [vite.config.js](vite.config.js)。

多人地图通过 `/api/world/ws` 持续同步车辆。地图后端默认在 `127.0.0.1:8080`，可用 `WORLD_API_PROXY_TARGET` 指定地址。要联调从地图进入聊天室的流程，以 `/chat/` 为 base 启动聊天室前端，并把 `CHAT_FRONTEND_PROXY_TARGET` 设为该开发服务的地址。地图语音接口使用 `MAP_VOICE_PROXY_TARGET`，默认连接 `127.0.0.1:18084`。

## 按改动找入口

| 要改什么 | 从哪里开始 |
| --- | --- |
| 首页、驾驶指南、联系方式 | [index.html](src/index.html) 写区域介绍和链接，[index.js](src/index.js) 读取站主资料并处理微信复制，[main.css](src/style/main.css) 控制布局。 |
| 出生点、岔路、区域位置 | [World/index.js](src/javascript/World/index.js) 的 `setSections()` 注册位置和预加载边界。[IntroSection.js](src/javascript/World/Sections/IntroSection.js) 管立体字块，[CrossroadsSection.js](src/javascript/World/Sections/CrossroadsSection.js) 管连接各区的石砖路。 |
| 岔口东侧的 GitHub 和年度工作画板 | [ProjectsSection.js](src/javascript/World/Sections/ProjectsSection.js) 配置图片和目标网址，[BoardViewer.js](src/javascript/World/Sections/BoardViewer.js) 选择靠近的画板并打开原图，[ProfilePreview.js](src/javascript/World/Sections/ProfilePreview.js) 控制 GitHub 长图滚动。 |
| 穿过城门后的联系展区 | [InformationSection.js](src/javascript/World/Sections/InformationSection.js) 从模型的 `asset.extras.contactExhibit` 读取展位布局。十个位置已使用四个。GitHub、163 邮箱、微信通过首页的 `data-contact` 控件执行操作，TikTok 是观赏雕塑。 |
| 岔口西侧的游乐场、地图彩蛋 | [PlaygroundSection.js](src/javascript/World/Sections/PlaygroundSection.js) 管球道、砖墙和各自的复位区。[EasterEggs.js](src/javascript/World/EasterEggs.js) 管问号和柠檬彩蛋。 |

## 模型如何加载和更新

1. **按距离加载。** 首屏请求公共资源和当前车型。车距区域边界 18 个场景单位时开始预加载，模型和碰撞体就绪后开放通行。调整范围或下载并发时，分别查看 [SectionStream.js](src/javascript/World/SectionStream.js) 和 [Resources.js](src/javascript/Resources.js)。
2. **按版本取文件。** 开发服务通过 `/api/assets` 获取线上版本，生产构建默认读取仓库的 [version](../../version)。前端用资源 ID 请求 `GET /api/releases/{version}/models?name=资源ID`，再用返回的签名地址从 MinIO 的 `website` 桶下载。排查模型缺失时，先在浏览器网络面板看版本和模型接口响应，再看签名文件请求。[模型地址解析](src/javascript/modelUrls.js)
3. **替换已有素材。** 按 [model-files.json](model-files.json) 找到 ID 对应的路径。例如 `informationStaticBase` 对应本地 `static/models/information/static/base.glb`。替换后运行 `shasum -a 256 static/models/information/static/base.glb`，更新 [model-library.json](../../deploy/model-library.json) 中对应路径的摘要。运行中的开发页读取已发布素材，本地模型修改在新资源版本发布后可见。
4. **新增素材或区域。** 为新的运行时素材登记资源 ID、相对路径和摘要，并在 [resourceGroups.js](src/javascript/resourceGroups.js) 中加入使用它的区域组。新区域还需在 `setSections()` 注册边界和挂载函数。发布脚本复用桶内已有的 `library/<SHA-256>` 对象，将运行时素材复制到 `model-files/<版本>/`。Blender 源文件放在 `resources/3d/`，与浏览器使用的 GLB 分开维护。

## 验证与发布

```sh
node --test test/*.test.js
npm run build
```

测试覆盖模型地址、分区预加载、画板比例和城门通行。运行和构建使用对应版本的云端模型。完整的离线模型测试需要按 [model-files.json](model-files.json) 将模型同步到本地 `static/`。模型以 [model-library.json](../../deploy/model-library.json) 中的 SHA-256 为准，可从项目 MinIO 的 `website/library/<SHA-256>` 恢复对应文件。城门测试还会解析 `static/models/information/static/base.glb` 和 `collision.glb`。构建产物在本目录的 `dist/`，在线模型仍通过后端获取。

改动画板或联系区后，在浏览器里实际打开 GitHub 和年度工作画板，检查各自的原图和目标网址，并试播 GitHub 长图。再从「驾驶指南」核对 CSDN、邮箱和微信复制。调整长城或道路后，驾车穿过南北门，确认碰撞体与门洞对齐。

发布站点时先更新仓库根目录的 `version`，再从仓库根目录准备并激活同版本的 Docker 镜像。云端独立 Nginx 容器接管 80/443，Go API、PostgreSQL 和 MinIO 由 Compose 运行。完整命令和回滚步骤见[部署说明](../../deploy/README.md)。

场景基于 Bruno Simon 的 Folio 2019，保留[原始 MIT 许可](license.md)。站点整体结构见[项目说明](../../README.md)。
