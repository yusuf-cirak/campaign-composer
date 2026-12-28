-- +goose Up
-- When the last ai call began. A call that may still answer is not treated as lost.
ALTER TABLE ai_calls ADD COLUMN run_started_at timestamptz;
