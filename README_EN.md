# Zhang Yuan’s personal site

Drive through Zhang Yuan’s name in 3D, visit the GitHub and annual work boards and contact area, or knock down the bowling pins. The site uses the handle **zhangyuan** and the nickname **源大侠**. [Visit the site](https://zhangyuan.click/) · [中文](README.md)

## Run locally

With Node.js 22 installed, start Vite and open the local URL it prints.

```sh
cd frontend/3d
npm ci
npm run dev
```

Drive with the arrow keys or WASD, brake with Space, and press R to right the car. Touch devices provide a joystick and driving buttons. Run `npm run build` to create a production build in `dist/`.

The frontend reads the public profile from `/api/site` and includes a local fallback. Vite proxies `/api/` to the public cloud API. Set `API_PROXY_TARGET=http://127.0.0.1:8080` to use a local backend.

## Services and assets

- `frontend/3d/` contains the Three.js and Cannon.js scene, GLB assets under `static/models/`, and Blender source files under `resources/3d/`.
- `server/` contains the Go 1.24 service. Configure `DATABASE_URL` and `ASSET_MANIFEST`, then run `go run .` in that directory. PostgreSQL stores the site profile and release manifest. The public endpoints are `/api/site`, `/api/assets`, and `/api/health`.
- `deploy/` contains the Docker Compose stack, Nginx configuration, and release scripts. The project’s `version` file identifies each release. The client requests signed URLs from the Go API for each region. MinIO stores all models and associated textures, and Nginx forwards signed downloads.

The original Folio 2019 scene is credited to Bruno Simon under the [MIT license](frontend/3d/license.md). The [Draco decoder notes](frontend/3d/static/draco/README.md) document its source and license.
