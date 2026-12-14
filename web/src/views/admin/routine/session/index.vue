<template>
    <div class="default-main">
        <TableHeader
            :manager="tableManager"
            v-model:com-search="tableManager.comSearch"
            :buttons="['refresh', 'comSearch', 'quickSearch', 'columnDisplay']"
        />
        <Table :manager="tableManager" />
    </div>
</template>

<script setup lang="ts">
import { deleteSession, deleteUserSessions } from '@/api/admin/routine/session'
import { TableManagerAPI } from '@/api/table'
import TableHeader from '@/components/table/header/index.vue'
import Table from '@/components/table/index.vue'
import { useTableManager } from '@/hooks/useTableManager'
import { auth } from '@/utils/common'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const tableManager = useTableManager({
    api: new TableManagerAPI('/admin/routine/session/'),
    table: {
        column: [
            {
                label: t('routine.session.account'),
                prop: 'username',
                align: 'center',
                operator: 'ILIKE',
                quickSearch: true,
                width: 150,
                formatter: (row: TableRow) => {
                    return row.nickname ? `${row.username} (${row.nickname})` : row.username
                },
            },
            { label: t('routine.session.browser'), prop: 'browser', align: 'center', operator: 'ILIKE', width: 150 },
            { label: t('routine.session.os'), prop: 'os', align: 'center', operator: 'ILIKE', width: 140 },
            {
                label: t('routine.session.device'),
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
                width: 90,
            },
            { label: 'IP', prop: 'ip', align: 'center', operator: 'ILIKE', quickSearch: true, width: 130 },
            {
                label: t('routine.session.current'),
                prop: 'current',
                align: 'center',
                render: 'tag',
                operator: false,
                custom: { current: 'success' },
                dict: { current: t('routine.session.currentDevice') },
                formatter: (row: TableRow) => (row.current ? 'current' : ''),
                width: 100,
            },
            {
                label: t('routine.session.loginAt'),
                prop: 'created_at',
                align: 'center',
                render: 'datetime',
                comSearchRender: 'datetime',
                sortable: 'custom',
                operator: 'BETWEEN',
                width: 160,
            },
            {
                label: t('routine.session.expireAt'),
                prop: 'expired_at',
                align: 'center',
                render: 'datetime',
                operator: false,
                width: 160,
            },
            {
                label: t('common.operate'),
                align: 'center',
                width: 170,
                render: 'buttons',
                operator: false,
                buttons: [
                    {
                        render: 'confirm',
                        name: 'kick',
                        title: t('routine.session.kick'),
                        text: '',
                        type: 'danger',
                        icon: 'lucide-monitor-x',
                        class: 'table-row-kick',
                        popconfirm: {
                            confirmButtonText: t('common.confirm'),
                            cancelButtonText: t('common.cancel'),
                            confirmButtonType: 'danger',
                            title: t('routine.session.kickTip'),
                        },
                        display: () => auth('delete'),
                        click: (row: TableRow) => {
                            deleteSession(row.id).then(() => tableManager.getData())
                        },
                    },
                    {
                        render: 'confirm',
                        name: 'kick-user',
                        title: t('routine.session.kickUser'),
                        text: '',
                        type: 'warning',
                        icon: 'lucide-user-x',
                        class: 'table-row-kick-user',
                        popconfirm: (context: TableContextData) => ({
                            confirmButtonText: t('common.confirm'),
                            cancelButtonText: t('common.cancel'),
                            confirmButtonType: 'danger',
                            title: t('routine.session.kickUserTip', { name: context.row?.username }),
                        }),
                        display: () => auth('delete-user'),
                        click: (row: TableRow) => {
                            deleteUserSessions(row.admin_id).then(() => tableManager.getData())
                        },
                    },
                ],
            },
        ],
        filter: {
            sort: 'created_at',
            order: 'desc',
        },
        // 只读表格：禁用双击行进入编辑（无编辑表单与 get 接口）
        dblClickNotEditColumn: ['all'],
    },
})

tableManager.initCtx()
tableManager.getData()
</script>

<style scoped lang="scss"></style>
