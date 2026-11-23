<template>
  <BaseDialog :show="show" :title="title" width="full" :z-index="60" @close="emit('close')">
    <div v-if="result" class="scheduled-result-detail space-y-4">
      <!-- 概要：模型、状态、时间、用时、思考强度 -->
      <dl class="grid grid-cols-2 gap-3 rounded-xl bg-gray-50 p-3 text-sm dark:bg-dark-900/60 md:grid-cols-5">
        <div class="col-span-2 min-w-0 md:col-span-1">
          <dt class="text-xs text-gray-500 dark:text-dark-400">模型</dt>
          <dd class="detail-model mt-0.5 break-all font-medium text-gray-900 dark:text-white">{{ modelLabel }}</dd>
        </div>
        <div>
          <dt class="text-xs text-gray-500 dark:text-dark-400">状态</dt>
          <dd class="mt-0.5"><span :class="['detail-status badge', status.badgeClass]">{{ status.label }}</span></dd>
        </div>
        <div class="min-w-0">
          <dt class="text-xs text-gray-500 dark:text-dark-400">执行时间</dt>
          <dd class="detail-time mt-0.5 break-words text-gray-900 dark:text-white">{{ formatResultTime(result) }}</dd>
        </div>
        <div>
          <dt class="text-xs text-gray-500 dark:text-dark-400">用时</dt>
          <dd class="detail-duration mt-0.5 text-gray-900 dark:text-white">{{ formatDuration(result.latency_ms) }}</dd>
        </div>
        <div class="min-w-0">
          <dt class="text-xs text-gray-500 dark:text-dark-400">思考强度</dt>
          <dd class="detail-effort mt-0.5 break-all text-gray-900 dark:text-white">{{ formatEffort(result.reasoning_effort) }}</dd>
        </div>
      </dl>

      <section class="space-y-2">
        <h4 class="text-sm font-medium text-gray-700 dark:text-gray-200">测试题提示词</h4>
        <pre
          v-if="result.question_prompt?.trim()"
          class="max-h-60 overflow-auto whitespace-pre-wrap break-words rounded-lg bg-gray-50 p-3 text-sm text-gray-900 dark:bg-dark-900/60 dark:text-gray-100"
        >{{ result.question_prompt }}</pre>
        <p v-else class="text-sm text-gray-500 dark:text-dark-400">本次结果未记录提示词</p>
      </section>

      <!-- 错误信息 -->
      <section v-if="hasError" class="detail-error space-y-2">
        <h4 class="text-sm font-medium text-red-600 dark:text-red-400">错误信息</h4>
        <pre
          class="max-h-[240px] overflow-auto whitespace-pre-wrap break-all rounded-lg bg-red-50 p-3 font-mono text-xs text-red-700 dark:bg-red-900/20 dark:text-red-300"
        >{{ result.error_message }}</pre>
      </section>

      <!-- 媒体结果：仅渲染经白名单校验的 URL -->
      <section v-if="medias.length > 0" class="detail-media space-y-2">
        <h4 class="text-sm font-medium text-gray-700 dark:text-gray-200">媒体结果</h4>
        <div class="grid gap-3 sm:grid-cols-2">
          <figure
            v-for="(item, index) in medias"
            :key="`${index}-${item.url}`"
            class="media-item flex min-w-0 flex-col gap-2 rounded-lg border border-gray-200 bg-gray-50 p-2 dark:border-dark-500 dark:bg-dark-800"
          >
            <template v-if="item.type === 'image' && !failedImages.has(item.url)">
              <img
                :src="item.url"
                :alt="`${modelLabel} 的结果图片 ${index + 1}`"
                class="media-image max-h-[480px] w-full rounded-md object-contain"
                referrerpolicy="no-referrer"
                @error="failedImages.add(item.url)"
              />
            </template>
            <p
              v-else-if="item.type === 'image'"
              class="media-failed flex h-32 items-center justify-center text-xs text-orange-600 dark:text-orange-400"
            >图片加载失败</p>
            <audio v-else-if="item.type === 'audio'" :src="item.url" controls preload="none" class="media-audio w-full" />
            <video
              v-else
              :src="item.url"
              controls
              preload="metadata"
              class="media-video max-h-[480px] w-full rounded-md bg-black"
            />
            <figcaption class="flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-dark-400">
              <span class="truncate">{{ item.mime_type || mediaTypeLabel[item.type] }}</span>
              <a
                :href="item.url"
                :download="`scheduled-test-${result.id}-${index + 1}`"
                target="_blank"
                rel="noopener noreferrer"
                class="btn btn-secondary btn-sm shrink-0"
              >
                <Icon name="download" size="sm" class="mr-1" />下载
              </a>
            </figcaption>
          </figure>
        </div>
      </section>

      <!-- 文本 / 文件结果 -->
      <section v-if="hasText" class="detail-text-section space-y-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h4 class="text-sm font-medium text-gray-700 dark:text-gray-200">
            执行结果<span v-if="artifact" class="ml-2 text-xs font-normal text-gray-500 dark:text-dark-400">{{ artifact.fileName }}</span>
          </h4>
          <div class="flex items-center gap-2">
            <button type="button" class="btn btn-secondary btn-sm copy-text" @click="copyText">
              <Icon name="copy" size="sm" class="mr-1" />{{ copied ? '已复制' : '复制' }}
            </button>
            <button
              v-if="artifact"
              type="button"
              class="btn btn-secondary btn-sm download-artifact"
              @click="downloadTestArtifact(artifact)"
            >
              <Icon name="download" size="sm" class="mr-1" />下载文件
            </button>
          </div>
        </div>
        <!-- SVG 仅以 <img> 展示（浏览器不会在 img 中执行脚本）；HTML 等一律当纯文本，不渲染 -->
        <img
          v-if="artifact && artifact.isSvg && artifact.objectUrl"
          :src="artifact.objectUrl"
          :alt="artifact.fileName"
          class="artifact-image max-h-[420px] w-full rounded-lg border border-gray-200 bg-gray-50 object-contain dark:border-dark-500 dark:bg-dark-800"
        />
        <pre
          class="detail-text max-h-[50vh] overflow-auto whitespace-pre-wrap break-words rounded-lg bg-gray-900 p-3 font-mono text-xs text-gray-100"
        >{{ result.response_text }}</pre>
      </section>

      <p
        v-if="!hasText && !hasError && medias.length === 0"
        class="detail-empty rounded-lg border border-dashed border-gray-200 py-10 text-center text-sm text-gray-400 dark:border-dark-600 dark:text-dark-500"
      >本次执行无结果内容</p>
    </div>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-secondary" @click="emit('close')">关闭</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, toRef, watch } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { downloadTestArtifact } from '@/utils/testArtifact'
import type { ScheduledResultView } from './resultTypes'
import {
  formatDuration,
  formatEffort,
  formatResultTime,
  safeMediaList,
  statusInfo,
  useResultArtifact
} from './resultDisplay'

const props = defineProps<{ show: boolean; result: ScheduledResultView | null }>()
const emit = defineEmits<{ close: [] }>()

const mediaTypeLabel = { image: '图片', audio: '音频', video: '视频' } as const

// 弹框关闭时不保留 SVG objectURL
const activeResult = computed(() => (props.show ? props.result : null))
const { artifact } = useResultArtifact(toRef(() => activeResult.value))

const failedImages = reactive(new Set<string>())
const copied = ref(false)

watch(
  () => props.result?.id,
  () => {
    failedImages.clear()
    copied.value = false
  }
)

const medias = computed(() => safeMediaList(props.result))
const hasText = computed(() => !!props.result?.response_text?.trim())
const hasError = computed(() => !!props.result?.error_message?.trim())
const modelLabel = computed(() => props.result?.model_id?.trim() || '未知模型')
const status = computed(() => statusInfo(props.result?.status ?? ''))
const title = computed(() => (props.result ? `测试结果详情 · ${modelLabel.value}` : '测试结果详情'))

async function copyText() {
  const text = props.result?.response_text ?? ''
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
    window.setTimeout(() => (copied.value = false), 1500)
  } catch {
    copied.value = false
  }
}
</script>
