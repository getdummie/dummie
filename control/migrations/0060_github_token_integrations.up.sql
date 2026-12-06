ALTER TABLE integrations DROP CONSTRAINT integrations_kind_check;
ALTER TABLE integrations ADD CONSTRAINT integrations_kind_check CHECK (kind IN ('github', 'github-token', 'gitlab', 'http'));

ALTER TABLE integrations ADD COLUMN token_login TEXT NOT NULL DEFAULT '';

ALTER TABLE integrations ADD CONSTRAINT integrations_github_token_shape CHECK (
    kind <> 'github-token' OR token_enc IS NOT NULL
);
