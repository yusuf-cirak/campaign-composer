-- +goose Up
-- How often the provider answered that it does not know the batch of an unclear delivery.
ALTER TABLE deliveries ADD COLUMN not_found_answers integer NOT NULL DEFAULT 0;
CREATE INDEX deliveries_unknown_idx ON deliveries (channel, next_check_at) WHERE status = 'unknown';
