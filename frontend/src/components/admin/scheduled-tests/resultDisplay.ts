/**
 * 定时测试结果卡片 / 详情弹框共用的展示工具：URL 安全校验、状态/耗时/时间格式化、SVG 产物托管。
 */
import { onBeforeUnmount, shallowRef, watch, type Ref } from 'vue'
import { formatDateTime } from '@/utils/format'
import {
  buildTestArtifact,
  revokeTestArtifact,
  type TestArtifact
} from '@/utils/testArtifact'
import type { ScheduledResultMedia, ScheduledResultView } from './resultTypes'

const SAFE_DATA_URL: Record<ScheduledResultMedia['type'], RegExp> = {
  image: /^data:image\/(png|jpe?g|gif|webp|avif|bmp);/i,
  audio: /^data:audio\/[a-z0-9.+-]+;/i,
  video: /^data:video\/[a-z0-9.+-]+;/i
}

/**
 * 媒体 URL 白名单：仅 http(s)、blob、站内相对路径，以及对应类型的 data URL。
 * javascript:、vbscript:、未知 scheme、协议相对地址（//host）一律拒绝，返回空串。
 */
export function sanitizeMediaUrl(raw: string | undefined | null, type: ScheduledResultMedia['type']): string {
  const url = (raw ?? '').trim()
  // 含控制字符（如 "java\nscript:"）一律拒绝，防止 scheme 绕过
  // eslint-disable-next-line no-control-regex
  if (!url || /[\u0000-\u001f\u007f]/.test(url)) return ''
  if (/^https?:\/\//i.test(url) || /^blob:/i.test(url)) return url
  if (/^\/(?![/\\])/.test(url)) return url
  if (/^data:/i.test(url)) return SAFE_DATA_URL[type].test(url) ? url : ''
  return ''
}

export interface SafeMedia extends ScheduledResultMedia {
  url: string
}

/** 过滤并清洗 media 列表，丢弃不安全或未知类型的项。 */
export function safeMediaList(result: ScheduledResultView | null | undefined): SafeMedia[] {
  const list: SafeMedia[] = []
  for (const item of result?.media ?? []) {
    if (!item || (item.type !== 'image' && item.type !== 'audio' && item.type !== 'video')) continue
    const url = sanitizeMediaUrl(item.url, item.type)
    if (url) list.push({ ...item, url })
  }
  return list
}

export type StatusTone = 'success' | 'danger' | 'warning' | 'gray'

export function statusInfo(status: string): { label: string; badgeClass: string } {
  const key = (status || '').trim().toLowerCase()
  if (key === 'success' || key === 'succeeded' || key === 'ok') {
    return { label: '成功', badgeClass: 'badge-success' }
  }
  if (key === 'failed' || key === 'fail' || key === 'error') {
    return { label: '失败', badgeClass: 'badge-danger' }
  }
  if (key === 'running' || key === 'pending') {
    return { label: key === 'running' ? '运行中' : '等待中', badgeClass: 'badge-warning' }
  }
  return { label: status || '未知', badgeClass: 'badge-gray' }
}

/** 用时：小于 1 秒显示毫秒，否则显示秒（1 位小数）。无效值显示 "—"。 */
export function formatDuration(latencyMs: number): string {
  const value = Number(latencyMs)
  if (!Number.isFinite(value) || value < 0) return '—'
  if (value < 1000) return `${Math.round(value)} ms`
  return `${(value / 1000).toFixed(1)} s`
}

export function formatResultTime(result: ScheduledResultView): string {
  return formatDateTime(result.started_at || result.finished_at) || '—'
}

export function formatEffort(effort: string): string {
  return (effort || '').trim() || '—'
}

/**
 * 从 response_text 提取文件产物（复用 testArtifact），并在内容变化/卸载时释放 SVG objectURL。
 * 仅 SVG 以 <img> 方式预览（脚本不会在 img 中执行），其他类型只当文本展示，不渲染 HTML。
 */
export function useResultArtifact(result: Ref<ScheduledResultView | null | undefined>) {
  const artifact = shallowRef<TestArtifact | null>(null)

  const release = () => {
    revokeTestArtifact(artifact.value)
    artifact.value = null
  }

  watch(
    () => [result.value?.id, result.value?.response_text] as const,
    () => {
      release()
      const text = result.value?.response_text ?? ''
      if (!text.trim()) return
      artifact.value = buildTestArtifact(text, `scheduled-test-${result.value?.id ?? 'result'}`)
    },
    { immediate: true }
  )

  onBeforeUnmount(release)
  return { artifact }
}
