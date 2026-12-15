<template>
    <div class="default-main dashboard">
        <!-- ==================== 欢迎条 ==================== -->
        <div class="welcome-bar">
            <img :src="DashboardHeaderIllustration" class="welcome-illustration" alt="" />
            <div class="welcome-content">
                <div class="hello">{{ greeting }}，{{ adminInfo.nickname }} 👋</div>
                <div class="tip">{{ $t('dashboard.welcomeTip') }}</div>
                <div class="welcome-meta">
                    <div class="meta-item">
                        <Icon :size="14" name="el-calendar" />
                        <span>{{ today }}</span>
                    </div>
                    <div class="meta-item">
                        <Icon :size="14" name="el-timer" />
                        <span>{{ nowTime }}</span>
                    </div>
                </div>
            </div>
        </div>

        <!-- ==================== KPI 卡片行 ==================== -->
        <div class="kpi-row" v-loading="loading">
            <div v-for="item in kpiList" :key="item.key" class="kpi-card">
                <div class="kpi-top">
                    <div class="kpi-title">{{ item.title }}</div>
                    <div class="kpi-icon">
                        <Icon :size="16" :name="item.icon" />
                    </div>
                </div>
                <div class="kpi-value">{{ item.value }}</div>
                <div class="kpi-sub">{{ item.sub }}</div>
            </div>
        </div>

        <!-- ==================== 登录趋势 + 系统信息 ==================== -->
        <div class="panel-row">
            <div class="card trend-card">
                <div class="card-header">
                    <div class="card-title">{{ $t('dashboard.loginTrend') }}</div>
                </div>
                <div ref="trendRef" class="trend-chart"></div>
            </div>

            <div class="card sys-card">
                <div class="card-header">
                    <div class="card-title">{{ $t('dashboard.systemInfo') }}</div>
                </div>
                <div class="sys-list" v-if="stats">
                    <div class="sys-item">
                        <span class="sys-label">Go</span>
                        <span class="sys-value">{{ stats.system.go_version }} · {{ stats.system.os }}/{{ stats.system.arch }}</span>
                    </div>
                    <div class="sys-item">
                        <span class="sys-label">{{ $t('dashboard.uptime') }}</span>
                        <span class="sys-value">{{ uptimeText }}</span>
                    </div>
                    <div class="sys-item">
                        <span class="sys-label">Goroutines</span>
                        <span class="sys-value">{{ stats.system.goroutines }}</span>
                    </div>
                    <div class="sys-item">
                        <span class="sys-label">{{ $t('dashboard.memory') }}</span>
                        <span class="sys-value">{{ stats.system.mem_alloc_mb }} MB</span>
                    </div>
                </div>
            </div>
        </div>

        <!-- ==================== 服务状态 ==================== -->
        <div class="panel-row">
            <div class="card svc-card">
                <div class="card-header">
                    <div class="card-title">{{ $t('dashboard.serviceStatus') }}</div>
                </div>
                <div class="svc-list" v-if="stats">
                    <div class="svc-item">
                        <div class="svc-name">
                            <span class="svc-dot" :class="stats.db.open_conns > 0 ? 'ok' : 'bad'"></span>
                            PostgreSQL
                        </div>
                        <div class="svc-detail">
                            {{ $t('dashboard.dbPool') }}: {{ stats.db.in_use }} {{ $t('dashboard.inUse') }} / {{ stats.db.idle }}
                            {{ $t('dashboard.idle') }} / {{ stats.db.open_conns }} {{ $t('dashboard.open') }}
                        </div>
                    </div>
                    <div class="svc-item">
                        <div class="svc-name">
                            <span class="svc-dot" :class="stats.redis.connected ? 'ok' : 'bad'"></span>
                            Redis
                        </div>
                        <div class="svc-detail">
                            <template v-if="stats.redis.pool">
                                {{ $t('dashboard.dbPool') }}: {{ redisInUse }} {{ $t('dashboard.inUse') }} / {{ stats.redis.pool.idle_conns }}
                                {{ $t('dashboard.idle') }} / {{ stats.redis.pool.total_conns }} {{ $t('dashboard.open') }}
                            </template>
                            <template v-else>
                                {{ stats.redis.connected ? $t('dashboard.connected') : $t('dashboard.disconnected') }}
                            </template>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>

<script setup lang="ts">
import { getDashboardStats, type DashboardStats } from '@/api/admin/dashboard'
import DashboardHeaderIllustration from '@/assets/svg/dashboard-illustration.svg'
import { useAdminInfo } from '@/stores/adminInfo'
import { useEventListener } from '@vueuse/core'
import { BarChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import * as echarts from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { debounce } from 'lodash-es'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'

echarts.use([BarChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

const adminInfo = useAdminInfo()
const { t } = useI18n()

// ==================== 欢迎条 ====================

const now = ref(new Date())
let clockTimer: ReturnType<typeof setInterval> | undefined

const greeting = computed(() => {
    const h = now.value.getHours()
    if (h < 6) return t('dashboard.greetingNight')
    if (h < 12) return t('dashboard.greetingMorning')
    if (h < 14) return t('dashboard.greetingNoon')
    if (h < 18) return t('dashboard.greetingAfternoon')
    return t('dashboard.greetingEvening')
})
const today = computed(() => now.value.toLocaleDateString())
const nowTime = computed(() => now.value.toLocaleTimeString())

// ==================== 统计数据 ====================

const stats = ref<DashboardStats | null>(null)
const loading = ref(false)

const kpiList = computed(() => {
    const c = stats.value?.counts
    return [
        {
            key: 'sessions',
            title: t('dashboard.kpiSessions'),
            value: String(c?.sessions_online ?? '-'),
            sub: t('dashboard.kpiSessionsSub'),
            icon: 'lucide-monitor-smartphone',
        },
        {
            key: 'loginToday',
            title: t('dashboard.kpiLoginToday'),
            value: String(c?.login_today ?? '-'),
            sub: t('dashboard.kpiLoginTodaySub'),
            icon: 'lucide-scroll-text',
        },
        { key: 'admins', title: t('dashboard.kpiAdmins'), value: String(c?.admins ?? '-'), sub: t('dashboard.kpiAdminsSub'), icon: 'el-user-filled' },
        {
            key: 'crontab',
            title: t('dashboard.kpiCrontab'),
            value: String(c?.crontab_enabled ?? '-'),
            sub: t('dashboard.kpiCrontabSub'),
            icon: 'lucide-clock',
        },
    ]
})

const redisInUse = computed(() => {
    const pool = stats.value?.redis.pool
    if (!pool) return 0
    return Math.max(pool.total_conns - pool.idle_conns, 0)
})

const uptimeText = computed(() => {
    const s = stats.value?.system.uptime_second ?? 0
    const d = Math.floor(s / 86400)
    const h = Math.floor((s % 86400) / 3600)
    const m = Math.floor((s % 3600) / 60)
    if (d > 0) return `${d}d ${h}h ${m}m`
    if (h > 0) return `${h}h ${m}m`
    return `${m}m ${s % 60}s`
})

// ==================== 登录趋势图 ====================

const trendRef = ref<HTMLElement | null>(null)
let trendChart: echarts.ECharts | null = null

const cssColor = (name: string, fallback: string) => getComputedStyle(document.documentElement).getPropertyValue(name).trim() || fallback

const renderTrend = () => {
    if (!trendRef.value || !stats.value) return
    if (!trendChart) trendChart = echarts.init(trendRef.value)
    const trend = stats.value.login_trend
    trendChart.setOption({
        grid: { left: 40, right: 20, top: 40, bottom: 30 },
        tooltip: { trigger: 'axis' },
        legend: { data: [t('dashboard.trendSuccess'), t('dashboard.trendFail')], top: 4 },
        xAxis: {
            type: 'category',
            data: trend.map((p) => p.date.slice(5)),
            axisLine: { lineStyle: { color: cssColor('--el-border-color', '#dcdfe6') } },
            axisLabel: { color: cssColor('--el-text-color-secondary', '#909399') },
        },
        yAxis: {
            type: 'value',
            minInterval: 1,
            splitLine: { lineStyle: { color: cssColor('--el-border-color-lighter', '#e4e7ed') } },
            axisLabel: { color: cssColor('--el-text-color-secondary', '#909399') },
        },
        series: [
            {
                name: t('dashboard.trendSuccess'),
                type: 'bar',
                data: trend.map((p) => p.success),
                barMaxWidth: 22,
                itemStyle: {
                    borderRadius: [4, 4, 0, 0],
                    color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                        { offset: 0, color: '#67c23a' },
                        { offset: 1, color: '#67c23a55' },
                    ]),
                },
            },
            {
                name: t('dashboard.trendFail'),
                type: 'bar',
                data: trend.map((p) => p.fail),
                barMaxWidth: 22,
                itemStyle: {
                    borderRadius: [4, 4, 0, 0],
                    color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                        { offset: 0, color: '#f56c6c' },
                        { offset: 1, color: '#f56c6c55' },
                    ]),
                },
            },
        ],
    })
}

const load = () => {
    loading.value = true
    getDashboardStats()
        .then((res) => {
            stats.value = res.data.data
            renderTrend()
        })
        .finally(() => {
            loading.value = false
        })
}

const onResize = debounce(() => trendChart?.resize(), 100)
useEventListener(window, 'resize', onResize)

onMounted(() => {
    clockTimer = setInterval(() => (now.value = new Date()), 1000)
    load()
})

onBeforeUnmount(() => {
    clearInterval(clockTimer)
    trendChart?.dispose()
    trendChart = null
})
</script>

<style scoped lang="scss">
.dashboard {
    display: flex;
    flex-direction: column;
    gap: 16px;
}

.welcome-bar {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 20px 24px;
    border-radius: 8px;
    background: var(--el-bg-color-overlay);
    box-shadow: var(--el-box-shadow-light);

    .welcome-illustration {
        width: 90px;
        flex-shrink: 0;
    }
    .hello {
        font-size: 20px;
        font-weight: 600;
        color: var(--el-text-color-primary);
    }
    .tip {
        margin-top: 6px;
        font-size: 13px;
        color: var(--el-text-color-secondary);
    }
    .welcome-meta {
        display: flex;
        gap: 16px;
        margin-top: 10px;
        .meta-item {
            display: flex;
            align-items: center;
            gap: 4px;
            font-size: 12px;
            color: var(--el-text-color-secondary);
        }
    }
}

.kpi-row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 16px;
}

.kpi-card {
    padding: 18px 20px;
    border-radius: 8px;
    background: var(--el-bg-color-overlay);
    box-shadow: var(--el-box-shadow-light);

    .kpi-top {
        display: flex;
        align-items: center;
        justify-content: space-between;
    }
    .kpi-title {
        font-size: 13px;
        color: var(--el-text-color-secondary);
    }
    .kpi-icon {
        display: flex;
        align-items: center;
        justify-content: center;
        width: 32px;
        height: 32px;
        border-radius: 8px;
        color: var(--el-color-primary);
        background: var(--el-color-primary-light-9);
    }
    .kpi-value {
        margin-top: 10px;
        font-size: 28px;
        font-weight: 700;
        color: var(--el-text-color-primary);
    }
    .kpi-sub {
        margin-top: 6px;
        font-size: 12px;
        color: var(--el-text-color-secondary);
    }
}

.panel-row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
    gap: 16px;
}

.card {
    padding: 18px 20px;
    border-radius: 8px;
    background: var(--el-bg-color-overlay);
    box-shadow: var(--el-box-shadow-light);

    .card-header {
        margin-bottom: 12px;
    }
    .card-title {
        font-size: 15px;
        font-weight: 600;
        color: var(--el-text-color-primary);
    }
}

.trend-card {
    grid-column: span 2;
    min-width: 0;
}
.trend-chart {
    width: 100%;
    height: 260px;
}

.sys-list,
.svc-list {
    display: flex;
    flex-direction: column;
    gap: 12px;
}
.sys-item {
    display: flex;
    justify-content: space-between;
    font-size: 13px;
    .sys-label {
        color: var(--el-text-color-secondary);
    }
    .sys-value {
        color: var(--el-text-color-primary);
        font-weight: 500;
    }
}
.svc-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: 13px;
    .svc-name {
        display: flex;
        align-items: center;
        gap: 8px;
        font-weight: 500;
        color: var(--el-text-color-primary);
    }
    .svc-dot {
        width: 8px;
        height: 8px;
        border-radius: 50%;
        &.ok {
            background: var(--el-color-success);
        }
        &.bad {
            background: var(--el-color-danger);
        }
    }
    .svc-detail {
        color: var(--el-text-color-secondary);
    }
}
</style>
