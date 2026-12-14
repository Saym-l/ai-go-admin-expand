<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'delete', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import { getDefaultOptButtons } from '@/components/table/index'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/routine/login-log/'),
    table: {
        column: [
            { type: 'selection', align: 'center', operator: false },
            { label: 'ID', prop: 'id', align: 'center', operator: 'BETWEEN', width: 70 },
            { label: t('routine.loginLog.username'), prop: 'username', align: 'center', operator: 'ILIKE', quickSearch: true, width: 120 },
            { label: 'IP', prop: 'ip', align: 'center', operator: 'ILIKE', quickSearch: true, width: 120 },
            { label: t('routine.loginLog.browser'), prop: 'browser', align: 'center', operator: 'ILIKE', width: 140 },
            { label: t('routine.loginLog.os'), prop: 'os', align: 'center', operator: 'ILIKE', width: 130 },
            {
                label: t('routine.loginLog.device'),
                prop: 'device',
                align: 'center',
                render: 'tag',
                operator: 'eq',
                comSearchRender: 'select',
                custom: { desktop: 'primary', mobile: 'success', tablet: 'success', bot: 'warning', unknown: 'info' },
                dict: {
                    desktop: t('routine.session.deviceDesktop'),
                    mobile: t('routine.session.deviceMobile'),
                    tablet: t('routine.session.deviceTablet'),
                    bot: t('routine.session.deviceBot'),
                    unknown: t('routine.session.deviceUnknown'),
                },
                width: 85,
            },
            {
                label: t('routine.loginLog.status'),
                prop: 'status',
                align: 'center',
                render: 'tag',
                operator: 'eq',
                comSearchRender: 'select',
                custom: { success: 'success', fail: 'danger' },
                dict: {
                    success: t('routine.loginLog.statusSuccess'),
                    fail: t('routine.loginLog.statusFail'),
                },
                width: 85,
            },
            { label: t('routine.loginLog.message'), prop: 'message', align: 'center', operator: 'ILIKE', showOverflowTooltip: true },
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
                width: 80,
                render: 'buttons',
                buttons: getDefaultOptButtons(['delete']),
                operator: false,
            },
        ],
        filter: {
            sort: 'created_at',
            order: 'desc',
        },
        // 只读表格：禁用双击行进入编辑
        dblClickNotEditColumn: ['all'],
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
