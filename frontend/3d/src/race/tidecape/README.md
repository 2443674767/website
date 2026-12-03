# 潮岬环线 · 高山道具赛

模块版本为 2.0.0。面向访客的更新标题为「沿潮岬山路开一场道具赛」。更新说明为「驾驶赛车穿过潮汐拱桥、雪峰廊道和秋林山谷。在 10 公里环线上与电脑车手争位，也可与朋友双人同屏，用脉冲、减速带和护盾攻防。」

## 网站接入

使用个人站现有的 Vite 5 和 Three.js 0.164。宿主页面为容器指定高度，进入比赛时按需加载模块，离开时释放实例。以下示例从同级赛车入口调用。

```js
const { mountTidecape } = await import('./tidecape/index.js')
const race = mountTidecape(container, {
    onRaceEvent(event) { console.debug(event.kind, event.actor, event.target) }
})
await race.ready
// 宿主切换页面时执行，包括在载入期间离开。
race.dispose()
```

挂载返回的 `pause()` 可让站点弹窗暂停比赛。每个实例拥有独立的 Shadow DOM、键盘焦点、计时器和 WebGL 场景。单人模式支持键盘及触屏。双人上下分屏使用同一键盘。宿主可以传入 `modelUrl` 或 GLB 的 `modelBytes: ArrayBuffer`。线上通过当前发布版本的模型接口按需获取签名地址。

线上入口为 [小游戏厅的潮岬环线](https://zhangyuan.click/games/#tidecape)。开发服务也可打开 `/race/tidecape/index.html`。独立开发时可通过挂载参数传入本地模型字节。

## 比赛与模块

- `drive.js` 根据坡度、横坡、油门、制动和转向更新车辆。每秒模拟 120 次。
- `session.js` 管理四名车手、圈数、赛段、排名和输入。单人为一位玩家加三台电脑车，双人为两位玩家加两台电脑车。
- `opponents.js` 使用前方线路和弯道半径控制电脑车，沿用玩家车辆的动力学。
- `items.js` 负责 22 条补给线、库存、目标选择、命中和补给刷新。脉冲影响前方 150 米内最近的对手，减速带只影响经过同一车道的其他车手，护盾可在 6 秒内抵挡一次攻击。
- `scene.js` 负责模型载入、车辆和道具显示、驾驶镜头与分屏。 `ui.js`、`style.css` 负责界面。 `index.js` 管理挂载、焦点、暂停和释放。
- 玩法事件提供 `kind`、`actor` 以及交互时的 `target`、`item`。现阶段支持本机对战。将来接入站点联网房间时，应由房间服务判定库存、目标和命中，再向客户端广播。

## 地图与验证

赛道实长 10,043.89 米，宽 13.6 米，路面海拔约 20 至 198 米，每圈累计爬升约 437 米，最大纵坡约 18.3%。起跑线与其余五个计时点必须顺向依次通过。按赛段回正保留当前圈进度。P1 使用 WASD、E 与 R；P2 使用方向键、斜杠与 M。P 暂停。

`assets/route.json` 的每个采样依次为 Blender 平面 X、Y、高度 Z 及向车手左侧每米的高度改变量。转换到游戏坐标时使用 (X, Z, -Y)。GLB 使用米制 glTF 坐标，包含独立路面、出生点、计时点和补给标记。导入其他引擎时，为 01_DriveSurface 配置静态网格碰撞，并绑定本引擎的车辆与触发区。

从网站前端根目录运行 `node --test src/race/tidecape/*.test.js`。可编辑的 Blender 模型与生成器位于 `resources/tidecape/`。重新生成时设置 `TIDECAPE_WORK` 为中间产物目录，依次使用装有 NumPy、SciPy、Pillow 的 Python 执行 `prep.py` 和 `surface.py`，再用 Blender 5.2 后台执行 `build.py`。标牌生成器默认使用 macOS 字体目录，其他平台可通过 `TIDECAPE_FONT_DIR` 提供 DIN Condensed Bold.ttf 和 Arial Bold.ttf。生成器会同时写入 Blender 文件、GLB 和配套中心线。
