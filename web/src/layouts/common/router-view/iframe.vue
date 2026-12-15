<template>
    <div class="iframe-main" v-loading="loading">
        <iframe :src="iframeSrc" :style="iframeStyle(35)" height="100%" width="100%" id="iframe" @load="hideLoading"></iframe>
    </div>
</template>

<script setup lang="ts">
import { mainHeight as iframeStyle } from '@/utils/layout'
import { safeURL } from '@/utils/safeUrl'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'

const route = useRoute()
const loading = ref(true)
const iframeSrc = computed(() => safeURL((route.meta.url as string) || ''))

watch(iframeSrc, () => {
    loading.value = true
})

const hideLoading = () => {
    loading.value = false
}
</script>

<style scoped lang="scss">
.iframe-main {
    margin: var(--ag-main-space);
    iframe {
        border: none;
    }
}
</style>
