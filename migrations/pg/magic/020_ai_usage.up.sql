CREATE TABLE ai_usage (
    id uuid PRIMARY KEY,
    actor_id text NOT NULL,
    flow text NOT NULL,
    model text NOT NULL,
    status text NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed')),
    input_tokens integer NOT NULL DEFAULT 0,
    output_tokens integer NOT NULL DEFAULT 0,
    thoughts_tokens integer NOT NULL DEFAULT 0,
    usage_known boolean NOT NULL DEFAULT false,
    duration_ms bigint NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ai_usage_created_idx ON ai_usage (created_at);
CREATE INDEX ai_usage_actor_created_idx ON ai_usage (actor_id, created_at);
INSERT INTO settings (key, value) VALUES ('ai', '{"enabled":true,"requests_per_day":200,"requests_per_minute":5}') ON CONFLICT (key) DO NOTHING;
