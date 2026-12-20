ALTER TABLE domains
    ADD COLUMN s3_bucket      TEXT NOT NULL DEFAULT '',
    ADD COLUMN s3_region      TEXT NOT NULL DEFAULT '',
    ADD COLUMN s3_endpoint    TEXT NOT NULL DEFAULT '',
    ADD COLUMN s3_cert_object TEXT NOT NULL DEFAULT '',
    ADD COLUMN s3_key_object  TEXT NOT NULL DEFAULT '',
    ADD COLUMN s3_auth        TEXT NOT NULL DEFAULT 'iam' CHECK (s3_auth IN ('iam', 'keys')),
    ADD COLUMN s3_role_arn    TEXT NOT NULL DEFAULT '';
