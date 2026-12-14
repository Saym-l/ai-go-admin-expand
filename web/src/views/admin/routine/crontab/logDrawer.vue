<template>
    <el-drawer v-model="visible" :title="drawerTitle" size="720" :destroy-on-close="true">
        <div class="log-drawer-body">
            <div class="log-toolbar">
                <el-button v-blur @click="loadData" :loading="loading" circle>
                    <template #icon>
                        <Icon name="el-refresh" />
                    </template>
                </el-button>
            </div>
            <el-table v-loading="loading" :data="list" border stripe height="100%" class="log-table">
                <el-table-column label="ID" prop="id" width="70" align="center" />
                <el-table-column :label="t('routine.crontab.executeStatus')" prop="status" width="90" align="center">
                    <template #default="{ row }">
                        <el-tag :type="row.status == 'success' ? 'success' : 'danger'" disable-transitions>
                            {{ row.status == 'success' ? t('routine.crontab.success') : t('routine.crontab.fail') }}
                        </el-tag>
                    </template>
                </el-table-column>
                <el-table-column :label="t('routine.crontab.duration')" prop="duration" width="90" align="center">
                    <template #default="{ row }">{{ row.duration }}ms</template>
                </el-table-column>
                <el-table-column :label="t('routine.crontab.startedAt')" prop="started_at" width="170" align="center">
                    <template #default="{ row }">{{ formatTime(row.started_at) }}</template>
                </el-table-column>
                <el-table-column :label="t('routine.crontab.message')" prop="message">
                    <template #default="{ row }">
                        <div v-if="row.message" class="log-message-cell" @click="openDetail(row.message)">
                            <span class="log-message-preview">{{ row.message }}</span>
                        </div>
                    </template>
                </el-table-column>
            </el-table>
            <div class="log-pagination">
                <el-pagination
                    v-model:current-page="page"
                    v-model:page-size="limit"
                    :total="total"
                    :page-sizes="[10, 20, 50]"
                    layout="total, sizes, prev, pager, next"
                    @current-change="onCurrentChange"
                    @size-change="onSizeChange"
                />
            </div>
        </div>
    </el-drawer>

    <el-dialog v-model="detailVisible" :title="t('routine.crontab.messageDetail')" width="720px" append-to-body>
        <pre class="log-message-pre">{{ detailMessage }}</pre>
    </el-dialog>
</template>

<script setup lang="ts">
import Icon from '@/components/icon/index.vue'
import request from '@/utils/request'
import { dayjs } from 'element-plus'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const visible = ref(false)
const loading = ref(false)
const list = ref<AnyObj[]>([])
const total = ref(0)
const page = ref(1)
const limit = ref(10)
const crontabId = ref<number | string>('')
const drawerTitle = ref('')
const detailVisible = ref(false)
const detailMessage = ref('')

// 请求序号防乱序，避免快速切页或切换任务时旧响应覆盖新结果
let reqSeq = 0

const formatTime = (val: string) => {
    return val ? dayjs(val).format('YYYY-MM-DD HH:mm:ss') : ''
}

const openDetail = (msg: string) => {
    detailMessage.value = msg
    detailVisible.value = true
}

const loadData = () => {
    const seq = ++reqSeq
    loading.value = true
    request({
        url: '/admin/routine/crontab/log/list',
        method: 'POST',
        data: {
            page: page.value,
            limit: limit.value,
            sort: 'id',
            order: 'desc',
            wheres: [
                {
                    wheres: [{ field: 'crontab_id', operator: 'eq', value: crontabId.value }],
                },
            ],
        },
    })
        .then((res) => {
            if (seq !== reqSeq) return
            list.value = res.data.data.list
            total.value = res.data.data.total
        })
        .finally(() => {
            if (seq === reqSeq) {
                loading.value = false
            }
        })
}

const onCurrentChange = () => {
    loadData()
}

const onSizeChange = () => {
    page.value = 1
    loadData()
}

const open = (row: TableRow) => {
    crontabId.value = row.id
    drawerTitle.value = `【${row.title}】${t('routine.crontab.logOf')}`
    list.value = []
    total.value = 0
    page.value = 1
    visible.value = true
    loadData()
}

defineExpose({ open })
</script>

<style scoped lang="scss">
.log-drawer-body {
    display: flex;
    flex-direction: column;
    height: 100%;
    gap: 12px;
}
.log-toolbar {
    display: flex;
    justify-content: flex-end;
}
.log-table {
    flex: 1;
}
.log-pagination {
    display: flex;
    justify-content: flex-end;
}
.log-message-cell {
    cursor: pointer;
    color: var(--el-text-color-regular);
    &:hover {
        color: var(--el-color-primary);
    }
}
.log-message-preview {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}
.log-message-pre {
    margin: 0;
    padding: 12px;
    max-height: 60vh;
    overflow: auto;
    white-space: pre-wrap;
    word-break: break-all;
    background: var(--el-fill-color-light);
    border-radius: 4px;
    font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    font-size: 12px;
    line-height: 1.5;
}
</style>
