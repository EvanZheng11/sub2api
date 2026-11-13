<template>
  <!-- 固定 280x300 的结果卡片：整张卡是一个按钮，键盘/鼠标均可触发详情 -->
  <button
    type="button"
    class="scheduled-result-card group flex h-[300px] w-[280px] min-w-[280px] max-w-[280px] shrink-0 flex-col overflow-hidden rounded-2xl border border-gray-100 bg-white text-left shadow-card transition-all hover:border-primary-300 hover:shadow-lg focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-500/50 focus-visible:ring-offset-2 dark:border-dark-700/50 dark:bg-dark-800/50 dark:hover:border-primary-600 dark:focus-visible:ring-offset-dark-900"
    :aria-label="`查看详情：${modelLabel}，${status.label}`"
    @click="emit('inspect', result)"
  >
    <!-- 预览区：固定高度，内容不会撑开卡片 -->
    <span
      class="card-preview relative block h-[150px] w-full shrink-0 overflow-hidden border-b border-gray-100 bg-gray-50 dark:border-dark-700/50 dark:bg-dark-900/60"
    >
      <img
        v-if="previewImage"
        :src="previewImage"
        :alt="`${modelLabel} 的结果图片`"
        class="card-preview-image h-full w-full object-contain"
        loading="lazy"
        referrerpolicy="no-referrer"
        @error="imageFailed = true"
      />
      <span
        v-else-if="previewKind === 'media'"
        class="card-preview-media flex h-full w-full flex-col items-center justify-center gap-1 text-gray-500 dark:text-dark-400"
      >
        <Icon :name="firstMedia?.type === 'image' ? 'exclamationTriangle' : 'play'" size="lg" />
        <span class="text-xs">{{ mediaHint }}</span>
      </span>
      <span
        v-else-if="previewKind === 'error'"
        class="card-preview-error block h-full w-full overflow-hidden whitespace-pre-wrap break-all p-3 text-xs leading-5 text-red-600 line-clamp-6 dark:text-red-400"
      >{{ result.error_message }}</span>
      <span
        v-else-if="previewKind === 'text'"
        class="card-preview-text block h-full w-full overflow-hidden whitespace-pre-wrap break-all p-3 text-xs leading-5 text-gray-700 line-clamp-6 dark:text-dark-200"
        :class="{ 'font-mono': kindLabel === '文件' }"
      >{{ result.response_text }}</span>
      <span
        v-else
        class="card-preview-empty flex h-full w-full items-center justify-center text-xs text-gray-400 dark:text-dark-500"
      >无结果</span>

      <!-- 类型角标 -->
      <span
        class="absolute left-2 top-2 rounded-md bg-white/90 px-1.5 py-0.5 text-[11px] font-medium text-gray-600 shadow-sm dark:bg-dark-800/90 dark:text-dark-300"
      >{{ kindLabel }}</span>
    </span>

    <!-- 信息区 -->
    <span class="flex min-h-0 flex-1 flex-col justify-between gap-2 p-3">
      <span class="flex items-center justify-between gap-2">
        <span
          class="card-model min-w-0 flex-1 truncate text-sm font-medium text-gray-900 dark:text-white"
          :title="modelLabel"
        >{{ modelLabel }}</span>
        <span :class="['card-status badge shrink-0', status.badgeClass]">{{ status.label }}</span>
      </span>

      <span class="flex flex-col gap-1 text-xs text-gray-500 dark:text-dark-400">
        <span class="card-time flex items-center gap-1.5">
          <Icon name="calendar" size="xs" class="shrink-0" />
          <span class="truncate" :title="timeText">{{ timeText }}</span>
        </span>
        <span class="flex items-center justify-between gap-2">
          <span class="card-duration flex items-center gap-1.5">
            <Icon name="clock" size="xs" class="shrink-0" />
            <span>用时 {{ durationText }}</span>
          </span>
          <span
            class="card-effort min-w-0 truncate rounded bg-gray-100 px-1.5 py-0.5 text-[11px] text-gray-600 dark:bg-dark-700 dark:text-dark-300"
            :title="`思考强度：${effortText}`"
          >思考 {{ effortText }}</span>
        </span>
      </span>

      <span
        class="text-xs font-medium text-primary-600 group-hover:underline dark:text-primary-400"
      >查看详情</span>
    </span>
  </button>
</template>

<script setup lang="ts">
import { computed, ref, toRef, watch } from 'vue'
import Icon from '@/components/icons/Icon.vue'
import type { ScheduledResultView } from './resultTypes'
import {
  formatDuration,
  formatEffort,
  formatResultTime,
  safeMediaList,
  statusInfo,
  useResultArtifact
} from './resultDisplay'

const props = defineProps<{ result: ScheduledResultView }>()
const emit = defineEmits<{ inspect: [result: ScheduledResultView] }>()

const imageFailed = ref(false)
const { artifact } = useResultArtifact(toRef(props, 'result'))

const medias = computed(() => safeMediaList(props.result))
const firstMedia = computed(() => medias.value[0])
const firstImage = computed(() => medias.value.find((m) => m.type === 'image'))

// 切换结果时重置图片失败标记
watch(
  () => [props.result.id, firstImage.value?.url],
  () => {
    imageFailed.value = false
  }
)

// 优先级：媒体图 > SVG 产物 > 其他媒体占位 > 错误 > 文本
const previewImage = computed(() => {
  if (firstImage.value && !imageFailed.value) return firstImage.value.url
  if (!firstImage.value && artifact.value?.isSvg && artifact.value.objectUrl) return artifact.value.objectUrl
  return ''
})

const hasText = computed(() => !!props.result.response_text?.trim())
const hasError = computed(() => !!props.result.error_message?.trim())

const previewKind = computed<'image' | 'media' | 'error' | 'text' | 'empty'>(() => {
  if (previewImage.value) return 'image'
  if (firstMedia.value) return 'media'
  if (hasText.value) return 'text'
  if (hasError.value) return 'error'
  return 'empty'
})

const kindLabel = computed(() => {
  if (previewImage.value) return artifact.value?.isSvg && !firstImage.value ? 'SVG' : '图片'
  if (firstMedia.value) {
    return { image: '图片', audio: '音频', video: '视频' }[firstMedia.value.type]
  }
  if (hasText.value) {
    return artifact.value && !artifact.value.fileName.endsWith('.txt') ? '文件' : '文本'
  }
  if (hasError.value) return '错误'
  return '无结果'
})

const mediaHint = computed(() => {
  if (firstMedia.value?.type === 'image') return '图片加载失败'
  return firstMedia.value?.type === 'audio' ? '音频结果，点击查看' : '视频结果，点击查看'
})

const modelLabel = computed(() => props.result.model_id?.trim() || '未知模型')
const status = computed(() => statusInfo(props.result.status))
const timeText = computed(() => formatResultTime(props.result))
const durationText = computed(() => formatDuration(props.result.latency_ms))
const effortText = computed(() => formatEffort(props.result.reasoning_effort))
</script>
