import request from '@/utils/request'

/**
 * 立即执行一次定时任务
 */
export const runTask = (id: number | string) => {
    return request(
        {
            url: `/admin/routine/crontab/run/${id}`,
            method: 'POST',
        },
        {
            showSuccessMessage: true,
        }
    )
}
