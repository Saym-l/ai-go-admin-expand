import request from '@/utils/request'

/**
 * 在线会话（登录设备）信息
 */
export interface SessionItem {
    id: string
    admin_id: number
    username: string
    nickname: string
    ip: string
    user_agent: string
    browser: string
    os: string
    device: 'desktop' | 'mobile' | 'tablet' | 'bot' | 'unknown'
    current: boolean
    created_at: string
    expired_at: string
}

/**
 * 下线指定会话
 * @param id 会话标识（令牌哈希）
 */
export function deleteSession(id: string) {
    return request(
        {
            url: '/admin/routine/session/delete',
            method: 'POST',
            data: { id },
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 下线指定管理员账号的全部会话
 * @param adminId 管理员 ID
 */
export function deleteUserSessions(adminId: number) {
    return request<{ count: number }>(
        {
            url: '/admin/routine/session/delete-user',
            method: 'POST',
            data: { admin_id: adminId },
        },
        {
            showSuccessMessage: true,
        }
    )
}
