const base = import.meta.env.BASE_URL

export function chatPath(path) {
  return base + path.slice(1)
}

export function chatPage(pathname) {
  return pathname.slice(base.length - 1)
}
