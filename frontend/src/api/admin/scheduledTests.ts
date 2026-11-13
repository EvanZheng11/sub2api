/**
 * Admin Scheduled Tests API endpoints
 * Handles scheduled test plan management for account connectivity monitoring
 */

import { apiClient } from '../client'
import type {
  ScheduledTestPlan,
  ScheduledTestResult,
  ScheduledTestRunState,
  StartScheduledTestRunResponse,
  CreateScheduledTestPlanRequest,
  UpdateScheduledTestPlanRequest
} from '@/types'

/**
 * List all scheduled test plans for an account
 * @param accountId - Account ID
 * @returns List of scheduled test plans
 */
export async function listByAccount(accountId: number): Promise<ScheduledTestPlan[]> {
  const { data } = await apiClient.get<ScheduledTestPlan[]>(
    `/admin/accounts/${accountId}/scheduled-test-plans`
  )
  return data ?? []
}

/**
 * 按题库题目查询定时测试计划
 * @param testQuestionId - 题目 ID；省略时返回全部计划（定时测试页的「全部」标签）
 * @param limit - 可选返回条数上限
 * @returns 计划列表（含 account_name / question_title 展示字段）
 */
export async function listPlans(
  testQuestionId?: number,
  limit?: number
): Promise<ScheduledTestPlan[]> {
  const params: Record<string, number> = {}
  if (testQuestionId) params.test_question_id = testQuestionId
  if (limit) params.limit = limit
  const { data } = await apiClient.get<ScheduledTestPlan[]>('/admin/scheduled-test-plans', {
    params: Object.keys(params).length > 0 ? params : undefined
  })
  return data ?? []
}

/**
 * Create a new scheduled test plan
 * @param req - Plan creation request
 * @returns Created plan
 */
export async function create(req: CreateScheduledTestPlanRequest): Promise<ScheduledTestPlan> {
  const { data } = await apiClient.post<ScheduledTestPlan>(
    '/admin/scheduled-test-plans',
    req
  )
  return data
}

/**
 * Update an existing scheduled test plan
 * @param id - Plan ID
 * @param req - Fields to update
 * @returns Updated plan
 */
export async function update(id: number, req: UpdateScheduledTestPlanRequest): Promise<ScheduledTestPlan> {
  const { data } = await apiClient.put<ScheduledTestPlan>(
    `/admin/scheduled-test-plans/${id}`,
    req
  )
  return data
}

/**
 * Delete a scheduled test plan
 * @param id - Plan ID
 */
export async function deletePlan(id: number): Promise<void> {
  await apiClient.delete(`/admin/scheduled-test-plans/${id}`)
}

/**
 * List test results for a plan
 * @param planId - Plan ID
 * @param limit - Optional max number of results to return
 * @returns List of test results
 */
export async function listResults(planId: number, limit?: number): Promise<ScheduledTestResult[]> {
  const { data } = await apiClient.get<ScheduledTestResult[]>(
    `/admin/scheduled-test-plans/${planId}/results`,
    {
      params: limit ? { limit } : undefined
    }
  )
  return data ?? []
}

/**
 * 立即执行单条定时计划（不影响其启用状态与运行频率）
 * @param planId - Plan ID
 * @returns 受理结果（202：run_id + running）；404 计划不存在，409 该计划已在运行，503 并发饱和
 */
export async function runPlan(planId: number): Promise<StartScheduledTestRunResponse> {
  const { data } = await apiClient.post<StartScheduledTestRunResponse>(
    `/admin/scheduled-test-plans/${planId}/run`
  )
  return data
}

/**
 * 查询某次立即执行的状态
 * @param planId - Plan ID
 * @param runId - runPlan 返回的 run_id
 * @returns 该次执行的状态；404 可能是服务重启或任务已过期
 */
export async function getRunState(planId: number, runId: string): Promise<ScheduledTestRunState> {
  const { data } = await apiClient.get<ScheduledTestRunState>(
    `/admin/scheduled-test-plans/${planId}/runs/${encodeURIComponent(runId)}`
  )
  return data
}

export const scheduledTestsAPI = {
  listByAccount,
  listPlans,
  create,
  update,
  delete: deletePlan,
  listResults,
  runPlan,
  getRunState
}

export default scheduledTestsAPI
