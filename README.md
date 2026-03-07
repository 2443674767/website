# 🌐 Website 个人网站项目

基于 **Go + Vue + MySQL** 构建的个人技术网站，并结合 **3D 建模展示**，用于展示个人项目、技术博客以及交互式 3D 内容。

作者：Yuan Zhang

---

# 📖 项目介绍

**Website** 是一个个人技术展示网站，用于展示个人项目、技术文章以及技术能力。

系统采用 **前后端分离架构**：

* 后端：Go
* 前端：Vue
* 数据库：MySQL
* 3D展示：WebGL / GLB 模型

通过结合 **3D建模技术**，网站可以展示交互式模型内容，使技术展示更加直观和现代化。

---

# 🧱 系统架构

```
Website
│
├── frontend (Vue 前端)
│   ├── 页面UI
│   ├── 博客展示
│   ├── 3D模型渲染
│   └── API请求
│
├── backend (Go 后端)
│   ├── REST API
│   ├── 用户认证
│   ├── 内容管理
│   └── 数据处理
│
└── database (MySQL)
    ├── 用户数据
    ├── 文章数据
    ├── 项目信息
    └── 媒体资源
```

---

# 🚀 技术栈

## 后端

* Go
* RESTful API
* JWT 认证
* Web 服务开发

## 前端

* Vue3
* Vue Router
* Axios
* Three.js / WebGL（3D 渲染）

## 数据库

* MySQL
* SQL 数据建模
* 数据持久化

## 3D 建模

* Blender
* GLB / GLTF 模型
* Web 端 3D 渲染

---

# ✨ 项目功能

## 个人技术主页

* 个人信息展示
* 技术能力介绍
* 项目展示

## 技术博客系统

* 文章发布
* Markdown 支持
* 分类管理

## 3D 模型展示

* Web 端加载 3D 模型
* 交互式浏览
* 技术展示与可视化

## 后端 API 服务

* RESTful API
* 数据管理
* 内容服务

---

# 📂 项目结构

```
Website
├── backend                # Go 后端
│   ├── api
│   ├── controller
│   ├── service
│   ├── model
│   └── main.go
│
├── frontend               # Vue 前端
│   ├── src
│   ├── components
│   ├── views
│   └── assets
│
├── database               # 数据库脚本
│   └── schema.sql
│
└── README.md
```

---

# ⚙️ 项目运行

## 1 克隆项目

```
git clone https://github.com/2443674767/Website.git
cd Website
```

---

## 2 启动后端（Go）

```
cd backend
go mod tidy
go run main.go
```

---

## 3 启动前端（Vue）

```
cd frontend
npm install
npm run dev
```

---

## 4 初始化数据库

创建数据库：

```
CREATE DATABASE website;
```

导入数据结构：

```
mysql -u root -p website < schema.sql
```

---

# 🌍 网站地址

个人网站：

https://zhangyuan.click

---

# 👨‍💻 作者

**Yuan Zhang**

专注方向：

* 工业软件系统
* 后端架构开发
* IoT 数据平台
* 数字孪生技术

GitHub：

https://github.com/2443674767

---

# 📄 开源协议

本项目使用 **MIT License** 开源协议。
