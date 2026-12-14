import request from '@/utils/request'

export interface DashboardStats {
    system: {
        go_version: string
        os: string
        arch: string
        goroutines: number
        mem_alloc_mb: number
        uptime_second: number
    }
    db: { open_conns: number; in_use: number; idle: number }
    redis: {
        connected: boolean
        pool: {
            total_conns: number
            idle_conns: number
            stale_conns: number
            hits: number
            misses: number
            timeouts: number
        } | null
    }
    counts: {
        admins: number
        sessions_online: number
        login_today: number
        crontab_enabled: number
    }
    login_trend: { date: string; success: number; fail: number }[]
}

/**
 * 获取控制台聚合数据
 */
export function getDashboardStats() {
    return request<DashboardStats>({
        url: '/admin/dashboard',
        method: 'GET',
    })
}
