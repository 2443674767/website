// getRandomValues also works on local Wi-Fi HTTP origins used for development.
export function newRoomTicket() {
    const bytes = crypto.getRandomValues(new Uint8Array(16))
    return Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
}
