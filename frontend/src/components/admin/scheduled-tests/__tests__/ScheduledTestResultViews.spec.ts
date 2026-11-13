import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import ScheduledTestResultCard from '../ScheduledTestResultCard.vue'
import ScheduledTestResultDetailDialog from '../ScheduledTestResultDetailDialog.vue'
import { sanitizeMediaUrl } from '../resultDisplay'
import type { ScheduledResultView } from '../resultTypes'

const BaseDialogStub = defineComponent({
  props: { show: Boolean, title: String, width: String },
  emits: ['close'],
  setup(props, { slots, emit }) {
    return () =>
      props.show
        ? h('div', { class: 'dialog-stub', 'data-width': props.width }, [
            h('button', { class: 'stub-close', onClick: () => emit('close') }),
            slots.default?.(),
            slots.footer?.()
          ])
        : null
  }
})

function makeResult(patch: Partial<ScheduledResultView> = {}): ScheduledResultView {
  return {
    id: 1,
    status: 'success',
    response_text: '你好，世界',
    error_message: '',
    latency_ms: 2345,
    started_at: '2026-11-13T08:00:00Z',
    finished_at: '2026-11-13T08:00:02Z',
    model_id: 'gpt-5',
    reasoning_effort: 'high',
    ...patch
  }
}

const svgFence = '```svg\n<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>\n```'

let createObjectURL: ReturnType<typeof vi.fn>
let revokeObjectURL: ReturnType<typeof vi.fn>

beforeEach(() => {
  createObjectURL = vi.fn(() => 'blob:svg-1')
  revokeObjectURL = vi.fn()
  Object.defineProperty(URL, 'createObjectURL', { configurable: true, value: createObjectURL })
  Object.defineProperty(URL, 'revokeObjectURL', { configurable: true, value: revokeObjectURL })
})

afterEach(() => vi.restoreAllMocks())

describe('sanitizeMediaUrl', () => {
  it('放行 http(s)/blob/相对路径/匹配类型的 data URL', () => {
    expect(sanitizeMediaUrl('https://a.com/x.png', 'image')).toBe('https://a.com/x.png')
    expect(sanitizeMediaUrl('blob:abc', 'image')).toBe('blob:abc')
    expect(sanitizeMediaUrl('/files/1.png', 'image')).toBe('/files/1.png')
    expect(sanitizeMediaUrl('data:image/png;base64,AAA', 'image')).toContain('data:image/png')
  })
  it('拒绝 javascript、未知 scheme、协议相对地址、伪装与类型不符的 data URL', () => {
    for (const bad of ['javascript:alert(1)', 'JaVaScRiPt:alert(1)', 'java\nscript:alert(1)', 'vbscript:x', 'ftp://a/b', '//evil.com/x.png', 'data:text/html;base64,AAA', 'data:image/svg+xml;base64,AAA', '']) {
      expect(sanitizeMediaUrl(bad, 'image')).toBe('')
    }
    expect(sanitizeMediaUrl('data:image/png;base64,AAA', 'audio')).toBe('')
  })
})

describe('ScheduledTestResultCard', () => {
  it('展示固定尺寸、模型/状态/时间/用时/思考强度，并在点击时 emit inspect', async () => {
    const result = makeResult()
    const wrapper = mount(ScheduledTestResultCard, { props: { result } })
    const root = wrapper.get('button.scheduled-result-card')
    expect(root.classes()).toEqual(expect.arrayContaining(['h-[300px]', 'w-[280px]', 'shrink-0']))
    expect(wrapper.get('.card-model').text()).toBe('gpt-5')
    expect(wrapper.get('.card-status').text()).toBe('成功')
    expect(wrapper.get('.card-duration').text()).toContain('2.3 s')
    expect(wrapper.get('.card-effort').text()).toContain('high')
    expect(wrapper.get('.card-time').text()).not.toBe('')
    expect(wrapper.get('.card-preview-text').text()).toBe('你好，世界')
    await root.trigger('click')
    expect(wrapper.emitted('inspect')?.[0]).toEqual([result])
  })

  it('图片媒体用 object-contain 展示；加载失败降级为占位而不破布局', async () => {
    const wrapper = mount(ScheduledTestResultCard, {
      props: { result: makeResult({ media: [{ type: 'image', url: 'https://a.com/x.png' }] }) }
    })
    const img = wrapper.get('img.card-preview-image')
    expect(img.classes()).toContain('object-contain')
    expect(img.attributes('src')).toBe('https://a.com/x.png')
    await img.trigger('error')
    expect(wrapper.find('img.card-preview-image').exists()).toBe(false)
    expect(wrapper.get('.card-preview-media').text()).toContain('图片加载失败')
  })

  it('不安全的媒体 URL 被丢弃，不渲染 img', () => {
    const wrapper = mount(ScheduledTestResultCard, {
      props: { result: makeResult({ response_text: '', media: [{ type: 'image', url: 'javascript:alert(1)' }] }) }
    })
    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.find('.card-preview-empty').exists()).toBe(true)
  })

  it('SVG 文件结果以 objectURL 的 img 预览，卸载时释放', () => {
    const wrapper = mount(ScheduledTestResultCard, { props: { result: makeResult({ response_text: svgFence }) } })
    expect(wrapper.get('img.card-preview-image').attributes('src')).toBe('blob:svg-1')
    expect(wrapper.find('script').exists()).toBe(false)
    wrapper.unmount()
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:svg-1')
  })

  it('失败/空结果/超长模型名显示正常，且不使用 v-html', () => {
    const failed = mount(ScheduledTestResultCard, {
      props: { result: makeResult({ status: 'failed', response_text: '', error_message: '<img src=x onerror=alert(1)>', model_id: 'm'.repeat(300) }) }
    })
    expect(failed.get('.card-status').text()).toBe('失败')
    expect(failed.get('.card-preview-error').text()).toContain('<img src=x')
    expect(failed.find('.card-preview-error img').exists()).toBe(false)
    expect(failed.get('.card-model').classes()).toContain('truncate')

    const empty = mount(ScheduledTestResultCard, { props: { result: makeResult({ response_text: '', model_id: '', reasoning_effort: '', latency_ms: -1 }) } })
    expect(empty.get('.card-model').text()).toBe('未知模型')
    expect(empty.get('.card-preview-empty').text()).toBe('无结果')
    expect(empty.get('.card-duration').text()).toContain('—')
  })
})

describe('ScheduledTestResultDetailDialog', () => {
  const mountDialog = (props: { show: boolean; result: ScheduledResultView | null }) =>
    mount(ScheduledTestResultDetailDialog, { props, global: { stubs: { BaseDialog: BaseDialogStub } } })

  it('show=false 或 result=null 时不渲染内容；关闭事件透传', async () => {
    expect(mountDialog({ show: false, result: makeResult() }).find('.scheduled-result-detail').exists()).toBe(false)
    const wrapper = mountDialog({ show: true, result: makeResult() })
    expect(wrapper.get('.dialog-stub').attributes('data-width')).toBe('full')
    await wrapper.get('.stub-close').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(1)
  })

  it('展示完整文本与概要信息', () => {
    const long = 'x'.repeat(5000)
    const wrapper = mountDialog({ show: true, result: makeResult({ response_text: long }) })
    expect(wrapper.get('.detail-text').text()).toBe(long)
    expect(wrapper.get('.detail-model').text()).toBe('gpt-5')
    expect(wrapper.get('.detail-status').text()).toBe('成功')
    expect(wrapper.get('.detail-duration').text()).toBe('2.3 s')
    expect(wrapper.get('.detail-effort').text()).toBe('high')
  })

  it('文件结果提供 SVG 预览与下载，HTML 不被渲染，关闭后释放 objectURL', async () => {
    const wrapper = mountDialog({ show: true, result: makeResult({ response_text: svgFence }) })
    expect(wrapper.get('img.artifact-image').attributes('src')).toBe('blob:svg-1')
    expect(wrapper.find('button.download-artifact').exists()).toBe(true)
    await wrapper.setProps({ show: false })
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:svg-1')

    const html = mountDialog({ show: true, result: makeResult({ response_text: '```html\n<h1 onclick="x()">hi</h1>\n```' }) })
    expect(html.find('h1').exists()).toBe(false)
    expect(html.get('.detail-text').text()).toContain('<h1')
  })

  it('图片/音频/视频仅渲染安全 URL，图片失败显示占位', async () => {
    const wrapper = mountDialog({
      show: true,
      result: makeResult({
        media: [
          { type: 'image', url: 'https://a.com/1.png' },
          { type: 'audio', url: 'https://a.com/1.mp3' },
          { type: 'video', url: 'javascript:alert(1)' }
        ]
      })
    })
    expect(wrapper.findAll('.media-item')).toHaveLength(2)
    expect(wrapper.find('audio.media-audio').exists()).toBe(true)
    expect(wrapper.find('video').exists()).toBe(false)
    await wrapper.get('img.media-image').trigger('error')
    expect(wrapper.find('img.media-image').exists()).toBe(false)
    expect(wrapper.get('.media-failed').text()).toContain('图片加载失败')
  })

  it('错误与空结果状态', () => {
    const err = mountDialog({ show: true, result: makeResult({ status: 'failed', response_text: '', error_message: 'boom' }) })
    expect(err.get('.detail-error').text()).toContain('boom')
    expect(err.get('.detail-status').text()).toBe('失败')
    const empty = mountDialog({ show: true, result: makeResult({ response_text: '' }) })
    expect(empty.find('.detail-empty').exists()).toBe(true)
  })
})
