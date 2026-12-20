UPDATE domains SET cert_mode = 'upload' WHERE cert_mode = 's3_pull';

ALTER TABLE domains
    DROP COLUMN s3_bucket,
    DROP COLUMN s3_region,
    DROP COLUMN s3_endpoint,
    DROP COLUMN s3_cert_object,
    DROP COLUMN s3_key_object,
    DROP COLUMN s3_auth,
    DROP COLUMN s3_role_arn;
