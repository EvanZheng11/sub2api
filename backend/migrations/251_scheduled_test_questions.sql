-- 定时题库测试：旧计划保持 NULL 题目及默认档位，历史快照不跟随题库修改/删除。
ALTER TABLE scheduled_test_plans
    ADD COLUMN IF NOT EXISTS test_question_id BIGINT,
    ADD COLUMN IF NOT EXISTS reasoning_effort VARCHAR(16) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_stp_test_question_id ON scheduled_test_plans(test_question_id);

ALTER TABLE scheduled_test_results
    ADD COLUMN IF NOT EXISTS model_id VARCHAR(100) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS reasoning_effort VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS test_question_id BIGINT,
    ADD COLUMN IF NOT EXISTS question_title TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS question_prompt TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS question_type VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS account_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS media JSONB NOT NULL DEFAULT '[]'::jsonb;
