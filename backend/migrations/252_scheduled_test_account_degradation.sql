ALTER TABLE scheduled_test_plans
    ADD COLUMN degradation_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN degradation_match_text TEXT NOT NULL DEFAULT '';

ALTER TABLE accounts ADD COLUMN degraded BOOLEAN NOT NULL DEFAULT FALSE;
