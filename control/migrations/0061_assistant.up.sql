-- One row at most: the model the in-app assistant talks to.
CREATE TABLE assistant_config (
    id         BOOLEAN PRIMARY KEY DEFAULT true CHECK (id),
    enabled    BOOLEAN NOT NULL DEFAULT false,
    format     TEXT NOT NULL CHECK (format IN ('openai', 'anthropic', 'bedrock')),
    base_url   TEXT NOT NULL DEFAULT '',
    model      TEXT NOT NULL,
    region     TEXT NOT NULL DEFAULT '',
    sealed_key BYTEA,
    updated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE assistant_conversations (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title      TEXT NOT NULL DEFAULT '' CHECK (length(title) <= 200),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_assistant_conversations_user ON assistant_conversations (user_id, updated_at DESC);

CREATE TABLE assistant_messages (
    id              BIGSERIAL PRIMARY KEY,
    conversation_id UUID NOT NULL REFERENCES assistant_conversations(id) ON DELETE CASCADE,
    message         JSONB NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_assistant_messages_conversation ON assistant_messages (conversation_id, id);
