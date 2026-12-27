-- +goose Up
CREATE TABLE customers (
    id            bigint PRIMARY KEY,
    first_name    text        NOT NULL,
    last_name     text        NOT NULL,
    email         text        NOT NULL,
    phone         text        NOT NULL,
    city          text        NOT NULL,
    birth_date    date        NOT NULL,
    gender        text        NOT NULL CHECK (gender IN ('female', 'male')),
    registered_at timestamptz NOT NULL
);

-- Current value only. A missing row means no consent.
CREATE TABLE customer_consents (
    customer_id bigint      NOT NULL REFERENCES customers,
    channel     text        NOT NULL CHECK (channel IN ('sms', 'email')),
    allowed     boolean     NOT NULL,
    updated_at  timestamptz NOT NULL,
    PRIMARY KEY (customer_id, channel)
);

-- One event is one row. The catalog in Go checks the types inside properties.
CREATE TABLE customer_behaviors (
    id            bigint PRIMARY KEY,
    customer_id   bigint      NOT NULL REFERENCES customers,
    behavior_type text        NOT NULL,
    occurred_at   timestamptz NOT NULL,
    properties    jsonb       NOT NULL
);
CREATE INDEX customer_behaviors_customer_idx ON customer_behaviors (customer_id, behavior_type, occurred_at);

CREATE TABLE campaigns (
    id                     uuid PRIMARY KEY,
    owner_id               uuid        NOT NULL,
    prompt                 text        NOT NULL,
    status                 text        NOT NULL CHECK (status IN
        ('generating', 'ready', 'queued', 'sending', 'completed', 'rejected', 'failed')),
    version                bigint      NOT NULL DEFAULT 1,
    generation_id          uuid,
    brief                  jsonb,
    rule                   jsonb,
    unsupported            jsonb       NOT NULL DEFAULT '[]',
    unsupported_ack_at     timestamptz,
    include_blocked        boolean     NOT NULL DEFAULT false,
    channels               text[]      NOT NULL DEFAULT '{}' CHECK (channels <@ ARRAY ['sms', 'email']),
    recipient_counts       jsonb,
    rejection_reason       text,
    failure_stage          text CHECK (failure_stage IN ('rule', 'expansion')),
    failure_code           text,
    sms_text               text,
    email_content          jsonb,
    unique_recipient_count bigint,
    created_at             timestamptz NOT NULL DEFAULT now(),
    launched_at            timestamptz,
    expanded_at            timestamptz,
    finished_at            timestamptz,
    CHECK ((status = 'failed') = (failure_stage IS NOT NULL)),
    CHECK ((failure_stage IS NULL) = (failure_code IS NULL)),
    CHECK ((status = 'rejected') = (rejection_reason IS NOT NULL)),
    CHECK (status IN ('generating', 'rejected', 'failed') OR rule IS NOT NULL),
    CHECK (status NOT IN ('queued', 'sending', 'completed') OR (launched_at IS NOT NULL AND generation_id IS NULL))
);
CREATE INDEX campaigns_owner_idx ON campaigns (owner_id, created_at DESC);

-- One row is one generation. Automatic correction and retries add to the same row.
CREATE TABLE ai_calls (
    id            uuid PRIMARY KEY,
    campaign_id   uuid        NOT NULL REFERENCES campaigns,
    kind          text        NOT NULL CHECK (kind IN
        ('rule', 'content', 'audience_revision', 'sms_revision', 'email_revision')),
    instruction   text,
    model         text,
    status        text        NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    runs          integer     NOT NULL DEFAULT 0,
    retry_base    integer     NOT NULL DEFAULT 0,
    raw_response  text,
    corrected     boolean     NOT NULL DEFAULT false, -- set before the single correction call
    error         text,
    input_tokens  bigint      NOT NULL DEFAULT 0,
    output_tokens bigint      NOT NULL DEFAULT 0,
    cost_usd      numeric(12, 6) NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    CHECK ((status = 'failed') = (error IS NOT NULL)),
    CHECK (retry_base <= runs)
);
CREATE INDEX ai_calls_campaign_idx ON ai_calls (campaign_id);

-- Checked at commit: a new campaign is written before the generation it points to.
ALTER TABLE campaigns
    ADD FOREIGN KEY (generation_id) REFERENCES ai_calls DEFERRABLE INITIALLY DEFERRED;

CREATE TABLE ai_budget (
    day          date PRIMARY KEY,
    reserved_usd numeric(12, 6) NOT NULL DEFAULT 0 CHECK (reserved_usd >= 0),
    spent_usd    numeric(12, 6) NOT NULL DEFAULT 0 CHECK (spent_usd >= 0)
);

-- blocked_at is empty while only the first of two needed errors was seen.
CREATE TABLE address_blocks (
    id            uuid PRIMARY KEY     DEFAULT uuidv7(),
    customer_id   bigint      NOT NULL REFERENCES customers,
    channel       text        NOT NULL CHECK (channel IN ('sms', 'email')),
    address_hash  bytea       NOT NULL,
    reason        text        NOT NULL,
    provider_code text        NOT NULL,
    campaign_id   uuid        NOT NULL REFERENCES campaigns,
    created_at    timestamptz NOT NULL DEFAULT now(),
    blocked_at    timestamptz,
    lifted_at     timestamptz,
    UNIQUE (campaign_id, customer_id, channel)
);
CREATE INDEX address_blocks_open_idx ON address_blocks (customer_id, channel)
    WHERE blocked_at IS NOT NULL AND lifted_at IS NULL;

CREATE TABLE campaign_channels (
    campaign_id    uuid   NOT NULL REFERENCES campaigns,
    channel        text   NOT NULL CHECK (channel IN ('sms', 'email')),
    status         text   NOT NULL CHECK (status IN ('sending', 'cancelling', 'cancelled', 'completed')),
    target_count   bigint NOT NULL,
    last_served_at timestamptz,
    cancel_reason  text CHECK (cancel_reason IN ('user', 'content_rejected', 'request_rejected')),
    finished_at    timestamptz,
    PRIMARY KEY (campaign_id, channel),
    CHECK ((status IN ('cancelling', 'cancelled')) = (cancel_reason IS NOT NULL)),
    CHECK ((status IN ('cancelled', 'completed')) = (finished_at IS NOT NULL))
);
CREATE INDEX campaign_channels_sending_idx ON campaign_channels (channel, last_served_at) WHERE status = 'sending';

CREATE TABLE campaign_stats (
    campaign_id uuid   NOT NULL,
    channel     text   NOT NULL,
    status      text   NOT NULL,
    reason      text   NOT NULL DEFAULT '',
    count       bigint NOT NULL CHECK (count >= 0),
    PRIMARY KEY (campaign_id, channel, status, reason),
    FOREIGN KEY (campaign_id, channel) REFERENCES campaign_channels
);

CREATE TABLE deliveries (
    id                 uuid PRIMARY KEY DEFAULT uuidv7(),
    campaign_id        uuid     NOT NULL,
    customer_id        bigint   NOT NULL REFERENCES customers,
    channel            text     NOT NULL,
    status             text     NOT NULL CHECK (status IN
        ('pending', 'sending', 'unknown', 'provider_sent', 'delivered', 'failed', 'skipped', 'unconfirmed')),
    reason             text     NOT NULL DEFAULT '',
    attempts           integer  NOT NULL DEFAULT 0,
    ambiguous_attempts integer  NOT NULL DEFAULT 0,
    next_attempt_at    timestamptz,
    batch_id           uuid,
    provider_sent_at   timestamptz,
    next_check_at      timestamptz,
    UNIQUE (campaign_id, customer_id, channel),
    FOREIGN KEY (campaign_id, channel) REFERENCES campaign_channels,
    CHECK ((next_attempt_at IS NOT NULL) = (status = 'pending' AND reason = 'retry')),
    CHECK (status <> 'pending' OR reason IN ('', 'retry')),
    CHECK ((status IN ('failed', 'skipped', 'unconfirmed')) = (reason NOT IN ('', 'retry'))),
    CHECK (status NOT IN ('sending', 'unknown', 'provider_sent') OR batch_id IS NOT NULL),
    CHECK ((status IN ('unknown', 'provider_sent')) = (next_check_at IS NOT NULL))
);
CREATE INDEX deliveries_pending_idx ON deliveries (channel, campaign_id, next_attempt_at) WHERE status = 'pending';
CREATE INDEX deliveries_batch_idx ON deliveries (batch_id);
CREATE INDEX deliveries_check_idx ON deliveries (next_check_at) WHERE next_check_at IS NOT NULL;
CREATE INDEX deliveries_sending_idx ON deliveries (channel) WHERE status = 'sending';

-- No foreign keys: the provider may report a delivery we do not know.
CREATE TABLE webhook_events (
    event_id     text PRIMARY KEY,
    delivery_id  uuid        NOT NULL,
    batch_id     uuid        NOT NULL,
    status       text        NOT NULL,
    error_code   text,
    occurred_at  timestamptz NOT NULL,
    received_at  timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz
);
CREATE INDEX webhook_events_open_idx ON webhook_events (received_at) WHERE processed_at IS NULL;

CREATE TABLE channel_state (
    channel              text PRIMARY KEY CHECK (channel IN ('sms', 'email')),
    next_send_at         timestamptz NOT NULL DEFAULT now(),
    turn_no              bigint      NOT NULL DEFAULT 0,
    paused_until         timestamptz,
    pause_reason         text CHECK (pause_reason IN ('rate_limited', 'unavailable', 'auth')),
    consecutive_failures integer     NOT NULL DEFAULT 0,
    CHECK ((paused_until IS NULL) = (pause_reason IS NULL))
);
INSERT INTO channel_state (channel) VALUES ('sms'), ('email');
