ALTER TABLE scheduled_test_plans
    ADD COLUMN IF NOT EXISTS degradation_on_mismatch BOOLEAN NOT NULL DEFAULT FALSE;
