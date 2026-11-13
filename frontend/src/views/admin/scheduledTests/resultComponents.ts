/**
 * 定时测试页与「结果卡片 / 详情弹框」的集成点。
 *
 * 卡片与详情弹框由并行任务实现在 frontend/src/components/admin/scheduled-tests/ 下，
 * 页面只依赖本模块，避免各处散落对组件的直接引用；单测可整体 mock 本模块，
 * 在组件尚未合入时也能覆盖页面交互。
 */
import ScheduledTestResultCard from '@/components/admin/scheduled-tests/ScheduledTestResultCard.vue'
import ScheduledTestResultDetailDialog from '@/components/admin/scheduled-tests/ScheduledTestResultDetailDialog.vue'
import type { ScheduledResultView } from '@/components/admin/scheduled-tests/resultTypes'

export { ScheduledTestResultCard, ScheduledTestResultDetailDialog }
export type { ScheduledResultView }
