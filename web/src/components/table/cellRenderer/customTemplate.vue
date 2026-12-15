<template>
    <div>
        <div v-html="html"></div>
    </div>
</template>

<script setup lang="ts">
import { CellRendererProps } from '@/components/table/types'
import DOMPurify from 'dompurify'
import { computed } from 'vue'

const props = defineProps<CellRendererProps>()

const html = computed(() => {
    const raw = props.columnConfig.customTemplate?.(props.row, props.columnConfig, props.column, props.cellValue, props.index) ?? ''
    return DOMPurify.sanitize(raw)
})
</script>
