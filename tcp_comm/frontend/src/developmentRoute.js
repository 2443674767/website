// An empty target starts a discussion; a number identifies a public requirement.
export function developmentTarget(hash = location.hash) {
  const match = /^#development(?:\/([1-9]\d*))?$/.exec(hash)
  return match ? (match[1] || '') : null
}

// Two newly opened tabs must receive the same guest and memory cookies before writing.
export function withBrowserLock(name, action) {
  return navigator.locks ? navigator.locks.request('lan-chat:' + name, action) : action()
}
