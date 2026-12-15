import router from '@/router/index'
import { useAdminInfo } from '@/stores/adminInfo'
import { ADMIN_INFO } from '@/stores/constant/cacheKey'
import { useMenu } from '@/stores/menu'
import { useNavTab } from '@/stores/navTab'
import { Local } from '@/utils/storage'

/**
 * 清理后台登录态、菜单、权限节点和标签页，避免 401 或切换账号后残留上一账号状态
 */
export function resetAdminSession() {
    const adminInfo = useAdminInfo()
    adminInfo.$reset()
    Local.remove(ADMIN_INFO)

    const menu = useMenu()
    menu.setRawData([])
    menu.setChildren([])
    menu.authNodeFill(new Map())

    const navTab = useNavTab()
    navTab._closeTabs(false)
    navTab.state.activeIndex = 0
    navTab.state.activeRoute = null
    navTab.state.activeFullScreen = false
}

let handlingUnauthorized = false

/** 处理接口返回的未登录状态；并发 401 只跳转一次 */
export function handleNeedLogin() {
    if (handlingUnauthorized) return
    handlingUnauthorized = true
    resetAdminSession()
    router.push({ name: 'admin/login' }).finally(() => {
        window.setTimeout(() => {
            handlingUnauthorized = false
        }, 500)
    })
}
