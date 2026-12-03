# 源大侠的小站

张源（zhangyuan）的个人网站。访客可以驾驶一辆 3D 小车，穿过姓名积木、GitHub 和年度工作画板、个人联系区和保龄球场。[访问小站](https://zhangyuan.click/) · [English](README_EN.md)

## 本地运行

在 Node.js 22 环境中启动前端，打开 Vite 输出的本地网址。

```sh
cd frontend/3d
npm ci
npm run dev
```

方向键或 WASD 控制车辆，空格刹车，R 键翻正。触屏设备使用屏幕上的摇杆和按钮。运行 `npm run build` 会生成 `dist/`。

前端通过同源的 `/api/site` 读取站主信息。单独启动前端也可使用页面内置的个人资料。开发服务默认将 `/api/` 转发到云端公开 API；调试本机后端时可设置 `API_PROXY_TARGET=http://127.0.0.1:8080`。

## 服务与资源

- `frontend/3d/` 使用 Three.js、Cannon.js 和 Vite。`static/models/` 保存场景资源，`resources/3d/` 保存 Blender 源文件。
- `server/` 是 Go 1.24 服务。配置 `DATABASE_URL` 和 `ASSET_MANIFEST` 后，在该目录运行 `go run .`。PostgreSQL 保存站主资料及发布清单，公开接口为 `/api/site`、`/api/assets` 和 `/api/health`。
- `deploy/` 包含 Docker Compose、Nginx 配置与发布脚本。发布版本来自项目根目录的 `version` 文件。模型和模型贴图保存在 MinIO。前端按区域向 Go API 申请一小时有效的下载地址，Nginx 转发签名请求。发布流程见[部署说明](deploy/README.md)。

3D 场景基于 Bruno Simon 的 Folio 2019，原始 MIT 许可保存在[前端许可证](frontend/3d/license.md)中。Draco 解码器的来源及许可证见[资源说明](frontend/3d/static/draco/README.md)。
