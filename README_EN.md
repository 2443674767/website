# 🌐 Website

Personal technical website built with **Go + Vue + MySQL**, integrating **3D modeling and visualization** for modern interactive web experiences.

> Author: Yuan Zhang
> Repository: Website

---

# 📖 Project Introduction

**Website** is a personal technical website designed to showcase projects, technical blogs, and interactive 3D content.

The system is built using a **modern full-stack architecture**:

* Backend: **Go**
* Frontend: **Vue**
* Database: **MySQL**
* Visualization: **3D Models (GLB / WebGL)**

The website integrates **3D modeling technology** to create a more immersive technical portfolio experience.

---

# 🧱 System Architecture

```
Website
│
├── frontend (Vue)
│   ├── UI Interface
│   ├── Blog Display
│   ├── 3D Model Rendering
│   └── API Requests
│
├── backend (Go)
│   ├── REST API
│   ├── Authentication
│   ├── Content Management
│   └── Data Processing
│
└── database (MySQL)
    ├── User
    ├── Articles
    ├── Projects
    └── Media Resources
```

---

# 🚀 Tech Stack

## Backend

* Go
* Gin / HTTP Framework
* RESTful API
* JWT Authentication

## Frontend

* Vue3
* Vue Router
* Axios
* WebGL / Three.js (3D Rendering)

## Database

* MySQL
* SQL schema design
* Data persistence

## 3D Visualization

* Blender (3D modeling)
* GLB / GLTF models
* Web-based rendering

---

# ✨ Features

### Personal Technical Homepage

* Project showcase
* Technical introduction
* Resume style presentation

### Technical Blog

* Article publishing
* Markdown support
* Category management

### 3D Interactive Content

* Web-based 3D models
* Interactive visualization
* Digital portfolio presentation

### Backend API System

* RESTful API design
* Content management
* Data persistence

---

# 📂 Project Structure

```
Website
├── backend
│   ├── api
│   ├── controller
│   ├── service
│   ├── model
│   └── main.go
│
├── frontend
│   ├── src
│   ├── components
│   ├── views
│   └── assets
│
├── database
│   └── schema.sql
│
└── README.md
```

---

# ⚙️ Installation

## 1 Clone Repository

```
git clone https://github.com/2443674767/Website.git
cd Website
```

---

## 2 Backend Setup (Go)

```
cd backend
go mod tidy
go run main.go
```

---

## 3 Frontend Setup (Vue)

```
cd frontend
npm install
npm run dev
```

---

## 4 Database

Create database:

```
CREATE DATABASE website;
```

Import schema:

```
mysql -u root -p website < schema.sql
```

---

# 🌍 Live Website

Personal Website:

```
https://zhangyuan.click
```

---

# 🧑‍💻 Author

**Yuan Zhang**

Software Engineer focused on:

* Industrial Systems
* Backend Architecture
* IoT Platforms
* Digital Twin Technology

GitHub:

```
https://github.com/2443674767
```

---

# 📄 License

This project is licensed under the **MIT License**.
