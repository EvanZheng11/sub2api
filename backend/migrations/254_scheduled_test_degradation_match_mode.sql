ALTER TABLE scheduled_test_plans
    ADD COLUMN IF NOT EXISTS degradation_match_mode TEXT NOT NULL DEFAULT 'contains'
        CONSTRAINT scheduled_test_plans_degradation_match_mode_check
        CHECK (degradation_match_mode IN ('contains', 'regex'));
