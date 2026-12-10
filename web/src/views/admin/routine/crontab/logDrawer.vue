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
                <el-table-column :label="t('routine.crontab.message')" prop="message" show-overflow-tooltip />
            </el-table>
            <div class="log-pagination">
                <el-pagination
                    v-model:current-page="page"
                    v-model:page-size="limit"
                    :total="total"
                    :page-sizes="[10, 20, 50]"
                    layout="total, sizes, prev, pager, next"
                    @current-change="loadData"
                    @size-change="loadData"
                />
            </div>
        </div>
    </el-drawer>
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

const formatTime = (val: string) => {
    return val ? dayjs(val).format('YYYY-MM-DD HH:mm:ss') : ''
}

const loadData = () => {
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
            list.value = res.data.data.list
            total.value = res.data.data.total
        })
        .finally(() => {
            loading.value = false
        })
}

const open = (row: TableRow) => {
    crontabId.value = row.id
    drawerTitle.value = `【${row.title}】${t('routine.crontab.logOf')}`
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
</style>
