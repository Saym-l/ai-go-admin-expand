<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'add', 'edit', 'delete', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table :manager="tableManager" />

        <DialogForm :manager="tableManager" v-model:form-items="tableManager.form.items!" />

        <LogDrawer ref="logDrawerRef" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import { getDefaultOptButtons } from '@/components/table/index'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { auth } from '@/utils/common'
import { ElMessage, TableColumnCtx } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DialogForm from './dialogForm.vue'
import LogDrawer from './logDrawer.vue'
import { runTask } from './index'
import { useTemplateRef } from 'vue'

const { t } = useI18n()
const logDrawerRef = useTemplateRef('logDrawerRef')

const optButtons = getDefaultOptButtons(['edit', 'delete'])
// 启用中的代码任务隐藏删除按钮；已自动禁用的孤儿代码任务允许点击删除（由后端权威校验是否仍在代码注册表）
for (const btn of optButtons) {
    if (btn.name === 'delete') {
        btn.display = (row: TableRow) => row.source !== 'code' || row.status === 'disable'
    }
}
optButtons.unshift(
    {
        render: 'tip',
        name: 'log',
        title: t('routine.crontab.log'),
        text: '',
        type: 'info',
        icon: 'lucide-scroll-text',
        class: 'table-row-log',
        display: () => auth('log/read'),
        click: (row: TableRow) => {
            logDrawerRef.value?.open(row)
        },
    },
    {
        render: 'tip',
        name: 'run',
        title: t('routine.crontab.run'),
        text: '',
        type: 'warning',
        icon: 'lucide-play',
        class: 'table-row-run',
        display: () => auth('run'),
        click: (row: TableRow) => {
            runTask(row.id)
        },
    }
)

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/routine/crontab/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70 },
            { label: t('routine.crontab.name'), prop: 'name', align: 'center', operator: 'ILIKE', quickSearch: true, width: 150 },
            { label: t('routine.crontab.title'), prop: 'title', align: 'center', operator: 'ILIKE', quickSearch: true, width: 140 },
            { label: t('routine.crontab.handler'), prop: 'handler', align: 'center', operator: 'ILIKE', width: 150 },
            { label: t('routine.crontab.cronExpr'), prop: 'cron_expr', align: 'center', operator: 'ILIKE', width: 140 },
            {
                label: t('routine.crontab.timeout'),
                prop: 'timeout',
                align: 'center',
                operator: 'BETWEEN',
                width: 105,
                formatter: (_row: TableRow, _col: TableColumnCtx<TableRow>, val: number) => {
                    return val > 0 ? `${val}s` : t('routine.crontab.inheritGlobal')
                },
            },
            {
                label: t('routine.crontab.source'),
                prop: 'source',
                align: 'center',
                render: 'tag',
                custom: { code: 'warning', manual: 'info' },
                dict: {
                    code: t('routine.crontab.sourceCode'),
                    manual: t('routine.crontab.sourceManual'),
                },
                operator: 'eq',
                width: 90,
            },
            {
                label: t('routine.crontab.status'),
                prop: 'status',
                align: 'center',
                render: 'switch',
                operator: 'eq',
                comSearchRender: 'select',
                dict: {
                    enable: t('routine.crontab.enable'),
                    disable: t('routine.crontab.disable'),
                },
                width: 90,
                customRenderAttr: {
                    switch: {
                        activeValue: 'enable',
                        inactiveValue: 'disable',
                    },
                },
            },
            {
                label: t('routine.crontab.lastRunAt'),
                prop: 'last_run_at',
                align: 'center',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                operator: 'BETWEEN',
                width: 160,
            },
            {
                label: t('common.createdAt'),
                prop: 'created_at',
                align: 'center',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                operator: 'BETWEEN',
                width: 160,
            },
            {
                label: t('common.operate'),
                align: 'center',
                width: 160,
                render: 'buttons',
                buttons: optButtons,
                operator: false,
            },
        ],
        filter: {
            sort: 'id',
            order: 'asc',
        },
    },
    before: {
        delete({ pks }: { pks: (string | number)[] }) {
            const pkSet = new Set(pks.map((v) => String(v)))
            const blocked = (tableManager.table.data ?? []).find(
                (row: TableRow) => pkSet.has(String(row.id)) && row.source === 'code' && row.status === 'enable'
            )
            if (blocked) {
                ElMessage.warning(t('routine.crontab.codeJobDeleteTip', { name: blocked.name }))
                return false
            }
        },
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
