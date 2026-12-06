DELETE FROM integrations WHERE kind = 'github-token';

ALTER TABLE integrations DROP CONSTRAINT integrations_github_token_shape;
ALTER TABLE integrations DROP COLUMN token_login;

ALTER TABLE integrations DROP CONSTRAINT integrations_kind_check;
ALTER TABLE integrations ADD CONSTRAINT integrations_kind_check CHECK (kind IN ('github', 'gitlab', 'http'));
