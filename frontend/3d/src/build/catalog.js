export const catalogURL = '/api/world/build-models'

export function fetchBuildCatalog() {
    const read = () => fetch(catalogURL, { cache: 'no-store' })
    // The first response establishes ownership via an HttpOnly cookie. Let it reach
    // the cookie jar before another tab asks for a visitor identity.
    return navigator.locks ? navigator.locks.request('build-model-catalog', read) : read()
}
