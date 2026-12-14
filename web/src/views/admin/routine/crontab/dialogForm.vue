<template>
    <!-- 对话框表单 -->
    <el-dialog
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="['create', 'update'].includes(manager.form.operate!)"
        @close="manager.toggleForm"
        :destroy-on-close="true"
        :draggable="true"
    >
        <template #header>
            <div class="title">
                {{ manager.form.operate == 'create' ? t('common.add') : t('common.edit') }}
            </div>
        </template>
        <el-scrollbar v-loading="manager.form.loading" class="ag-table-form-scrollbar">
            <div
                class="ag-operate-form"
                :class="'ag-' + manager.form.operate + '-form'"
                :style="config.layout.shrink ? '' : 'width: calc(100% - ' + manager.form.labelWidth! / 2 + 'px)'"
            >
                <el-form
                    ref="formRef"
                    @submit.prevent=""
                    @keyup.enter="onFormEnter"
                    :model="formItems"
                    :label-position="config.layout.shrink ? 'top' : 'right'"
                    :label-width="manager.form.labelWidth + 'px'"
                    :rules="rules"
                    v-if="!manager.form.loading"
                >
                    <el-form-item :label="t('routine.crontab.name')" prop="name">
                        <el-input v-model="formItems.name" type="string" :disabled="isCodeJob" :placeholder="t('routine.crontab.nameTip')"></el-input>
                    </el-form-item>

                    <el-form-item :label="t('routine.crontab.title')" prop="title">
                        <el-input
                            v-model="formItems.title"
                            type="string"
                            :disabled="isCodeJob"
                            :placeholder="t('common.pleaseEnter', { field: t('routine.crontab.title') })"
                        ></el-input>
                    </el-form-item>

                    <el-form-item :label="t('routine.crontab.handler')" prop="handler">
                        <el-select
                            v-model="formItems.handler"
                            :disabled="isCodeJob"
                            :placeholder="t('common.pleaseSelect', { field: t('routine.crontab.handler') })"
                            style="width: 100%"
                        >
                            <el-option v-for="item in handlerList" :key="item.name" :label="item.name + '（' + item.desc + '）'" :value="item.name" />
                        </el-select>
                    </el-form-item>

                    <el-form-item :label="t('routine.crontab.cronExpr')" prop="cron_expr">
                        <el-input
                            v-model="formItems.cron_expr"
                            type="string"
                            :disabled="isCodeJob"
                            :placeholder="t('routine.crontab.cronExprTip')"
                        ></el-input>
                    </el-form-item>

                    <el-form-item :label="t('routine.crontab.params')" prop="params">
                        <el-input
                            v-model="formItems.params"
                            type="textarea"
                            :rows="3"
                            :disabled="isCodeJob"
                            :placeholder="t('routine.crontab.paramsTip')"
                        ></el-input>
                    </el-form-item>

                    <el-form-item :label="t('routine.crontab.timeout')" prop="timeout">
                        <el-input-number
                            v-model="formItems.timeout"
                            :min="0"
                            :max="2147483647"
                            :step="1"
                            step-strictly
                            :placeholder="t('routine.crontab.timeoutTip')"
                            style="width: 100%"
                        />
                    </el-form-item>

                    <el-form-item :label="t('routine.crontab.status')" prop="status">
                        <el-radio-group v-model="formItems.status">
                            <el-radio value="enable">{{ t('routine.crontab.enable') }}</el-radio>
                            <el-radio value="disable">{{ t('routine.crontab.disable') }}</el-radio>
                        </el-radio-group>
                    </el-form-item>

                    <el-form-item :label="t('routine.crontab.remark')">
                        <el-input v-model="formItems.remark" type="string" :disabled="isCodeJob"></el-input>
                    </el-form-item>
                </el-form>
            </div>
        </el-scrollbar>
        <template #footer>
            <div :style="'width: calc(100% - ' + manager.form.labelWidth! / 1.8 + 'px)'">
                <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
                <el-button v-blur :loading="manager.form.submitLoading" @click="manager.submitForm(formRef)" type="primary">
                    {{ manager.form.operatePKs && manager.form.operatePKs.length > 1 ? t('common.saveAndContinue') : t('common.save') }}
                </el-button>
            </div>
        </template>
    </el-dialog>
</template>

<script setup lang="ts">
import request from '@/utils/request'
import { useConfig } from '@/stores/config'
import { buildValidatorRule } from '@/utils/validate'
import type { FormItemRule } from 'element-plus'
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const config = useConfig()
const formRef = useTemplateRef('formRef')
const formItems = defineModel<AnyObj>('formItems', { required: true })

// 代码定义任务只允许维护状态与超时时间，定义字段以代码为准
const isCodeJob = computed(() => props.manager.form.operate === 'update' && formItems.value.source === 'code')

const { t } = useI18n()

const rules: Partial<Record<string, FormItemRule[]>> = {
    name: [buildValidatorRule({ name: 'required', title: t('routine.crontab.name') })],
    title: [buildValidatorRule({ name: 'required', title: t('routine.crontab.title') })],
    handler: [buildValidatorRule({ name: 'required', title: t('routine.crontab.handler') })],
    cron_expr: [buildValidatorRule({ name: 'required', title: t('routine.crontab.cronExpr') })],
}

// 已注册的任务处理器列表
interface HandlerItem {
    name: string
    desc: string
}
const handlerList = ref<HandlerItem[]>([])
let handlersLoaded = false

const loadHandlers = () => {
    if (handlersLoaded) return
    request({
        url: '/admin/routine/crontab/handlers',
        method: 'GET',
    }).then((res) => {
        handlerList.value = res.data.data.list
        handlersLoaded = true
    })
}

// 忽略 textarea 内的回车，避免输入多行 JSON 参数时误触发表单提交
const onFormEnter = (e: KeyboardEvent) => {
    const target = e.target as HTMLElement | null
    if (target && target.tagName === 'TEXTAREA') return
    props.manager.submitForm(formRef.value)
}

// 打开弹窗时懒加载处理器列表，并在新增时设置默认值
watch(
    () => props.manager.form.operate,
    (operate) => {
        if (operate === 'create' || operate === 'update') {
            loadHandlers()
        }
        if (operate == 'create') {
            if (!formItems.value.status) {
                formItems.value.status = 'enable'
            }
            if (formItems.value.timeout === undefined) {
                formItems.value.timeout = 0
            }
        }
    },
    { immediate: true }
)
</script>

<style scoped lang="scss"></style>
