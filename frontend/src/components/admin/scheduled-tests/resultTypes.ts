/**
 * 定时测试结果展示契约 v1（纯展示用，不含接口逻辑）。
 */
export interface ScheduledResultMedia {
  type: 'image' | 'audio' | 'video'
  url: string
  mime_type?: string
}

export interface ScheduledResultView {
  id: number
  question_prompt?: string
  status: string
  response_text: string
  error_message: string
  latency_ms: number
  started_at: string
  finished_at: string
  model_id: string
  reasoning_effort: string
  media?: ScheduledResultMedia[]
}
