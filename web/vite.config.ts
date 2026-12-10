import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'
import type { ConfigEnv, UserConfig } from 'vite'
import { loadEnv } from 'vite'
import { lucideIconSplitPlugin } from './src/components/icon/vitePlugin.ts'
import { customHotUpdate } from './src/utils/vite.ts'

// https://vitejs.cn/config/
const viteConfig = ({ mode }: ConfigEnv): UserConfig => {
    const { VITE_PORT, VITE_OPEN, VITE_BASE_PATH, VITE_OUT_DIR, VITE_AXIOS_BASE_URL } = loadEnv(mode, process.cwd())

    // shell 环境变量优先于 .env 文件（?? 保留 shell 显式传空串的同源语义）
    const axiosBaseURL = process.env.VITE_AXIOS_BASE_URL ?? VITE_AXIOS_BASE_URL

    // dev 下同源路径（iframe 内嵌页面、静态资源等）代理到后端，
    // 如后台 iframe 菜单 /admin/queue/mon/ 经此到达 asynqmon
    const proxy = axiosBaseURL
        ? Object.fromEntries(
              ['/admin', '/common', '/static', '/ping'].map((p) => [
                  p,
                  { target: axiosBaseURL, changeOrigin: true },
              ]),
          )
        : undefined

    return {
        plugins: [vue(), lucideIconSplitPlugin(), customHotUpdate()],
        root: process.cwd(),
        resolve: {
            alias: {
                '@': resolve(import.meta.dirname, 'src'),
            },
        },
        base: VITE_BASE_PATH,
        server: {
            port: parseInt(VITE_PORT),
            open: VITE_OPEN != 'false',
            proxy,
        },
        build: {
            cssCodeSplit: false,
            sourcemap: false,
            outDir: VITE_OUT_DIR,
            emptyOutDir: true,
            chunkSizeWarningLimit: 1500,
        },
    }
}

export default viteConfig
