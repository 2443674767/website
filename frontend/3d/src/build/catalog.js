import { restoreAccount } from './account.js'

export const catalogURL = '/api/world/build-models'

export async function fetchBuildCatalog() {
    await restoreAccount()
    return fetch(catalogURL, {cache:'no-store', credentials:'same-origin'})
}
