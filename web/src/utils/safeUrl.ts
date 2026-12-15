/**
 * 校验并规范化可打开 URL：只允许 http/https 与站内相对路径，禁止 javascript:/data: 等危险协议
 */
export function safeURL(raw: string): string {
    const value = (raw || '').trim()
    if (!value) return ''
    if (value.startsWith('/') && !value.startsWith('//')) return value
    try {
        const url = new URL(value, window.location.origin)
        if (url.protocol === 'http:' || url.protocol === 'https:') return url.href
    } catch {
        return ''
    }
    return ''
}

export function openSafeURL(raw: string, target: '_blank' | '_self' = '_blank'): boolean {
    const url = safeURL(raw)
    if (!url) return false
    if (target === '_blank') {
        window.open(url, '_blank', 'noopener,noreferrer')
    } else {
        window.location.href = url
    }
    return true
}
