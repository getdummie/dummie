package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"control/internal/db"
)

const certModeS3Pull = "s3_pull"

const (
	s3AuthIAM  = "iam"
	s3AuthKeys = "keys"
)

const stageFetching = "fetching the certificate from the bucket"

type s3Credentials struct {
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	SessionToken    string `json:"session_token,omitempty"`
}

func parseS3Credentials(raw string) (s3Credentials, bool) {
	var c s3Credentials
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return s3Credentials{}, false
	}
	return c, c.AccessKeyID != "" && c.SecretAccessKey != ""
}

type s3SourceReq struct {
	Bucket          string `json:"bucket"`
	Region          string `json:"region"`
	Endpoint        string `json:"endpoint"`
	CertObject      string `json:"cert_object"`
	KeyObject       string `json:"key_object"`
	Auth            string `json:"auth"`
	RoleARN         string `json:"role_arn"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key"`
	SessionToken    string `json:"session_token"`
}

type s3SourceDTO struct {
	Bucket        string `json:"bucket"`
	Region        string `json:"region"`
	Endpoint      string `json:"endpoint"`
	CertObject    string `json:"cert_object"`
	KeyObject     string `json:"key_object"`
	Auth          string `json:"auth"`
	RoleARN       string `json:"role_arn"`
	CredentialSet bool   `json:"credential_set"`
}

func toS3SourceDTO(d db.Domain) s3SourceDTO {
	_, set := parseS3Credentials(d.AcmeCredentials)
	return s3SourceDTO{
		Bucket:        d.S3Bucket,
		Region:        d.S3Region,
		Endpoint:      d.S3Endpoint,
		CertObject:    d.S3CertObject,
		KeyObject:     d.S3KeyObject,
		Auth:          d.S3Auth,
		RoleARN:       d.S3RoleARN,
		CredentialSet: set,
	}
}

// normalizeS3Source returns the credentials to store, or "" to keep the stored ones.
func normalizeS3Source(req s3SourceReq, stored string) (s3SourceReq, string, error) {
	src := s3SourceReq{
		Bucket:     strings.TrimSpace(req.Bucket),
		Region:     strings.TrimSpace(req.Region),
		Endpoint:   strings.TrimRight(strings.TrimSpace(req.Endpoint), "/"),
		CertObject: strings.TrimLeft(strings.TrimSpace(req.CertObject), "/"),
		KeyObject:  strings.TrimLeft(strings.TrimSpace(req.KeyObject), "/"),
		Auth:       strings.TrimSpace(req.Auth),
		RoleARN:    strings.TrimSpace(req.RoleARN),
	}
	if src.Bucket == "" || strings.ContainsAny(src.Bucket, "/ ") {
		return src, "", errors.New("a bucket name is required, without a path or s3:// prefix")
	}
	if src.CertObject == "" || src.KeyObject == "" {
		return src, "", errors.New("both the certificate and the private key object keys are required")
	}
	if src.Endpoint != "" {
		u, err := url.Parse(src.Endpoint)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return src, "", errors.New("the endpoint must be an http(s) url")
		}
	}
	if src.RoleARN != "" && !strings.HasPrefix(src.RoleARN, "arn:") {
		return src, "", errors.New("the role must be an arn, like arn:aws:iam::123456789012:role/cert-reader")
	}

	switch src.Auth {
	case s3AuthIAM:
		return src, "", nil
	case s3AuthKeys:
		secret := strings.TrimSpace(req.SecretAccessKey)
		if secret == "" {
			if _, ok := parseS3Credentials(stored); !ok {
				return src, "", errors.New("an access key id and secret access key are required")
			}
			return src, "", nil
		}
		id := strings.TrimSpace(req.AccessKeyID)
		if id == "" {
			return src, "", errors.New("the access key id is required with the secret")
		}
		raw, err := json.Marshal(s3Credentials{
			AccessKeyID:     id,
			SecretAccessKey: secret,
			SessionToken:    strings.TrimSpace(req.SessionToken),
		})
		if err != nil {
			return src, "", err
		}
		return src, string(raw), nil
	}
	return src, "", errors.New("s3 auth must be iam or keys")
}

func certSourceClient(ctx context.Context, d db.Domain) (*s3.Client, error) {
	opts := []func(*awsconfig.LoadOptions) error{}
	if d.S3Region != "" {
		opts = append(opts, awsconfig.WithRegion(d.S3Region))
	}
	if d.S3Auth == s3AuthKeys {
		creds, ok := parseS3Credentials(d.AcmeCredentials)
		if !ok {
			return nil, errors.New("the s3 access keys are missing or unreadable; save them again")
		}
		opts = append(opts, awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			creds.AccessKeyID, creds.SecretAccessKey, creds.SessionToken,
		)))
	}

	cfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("could not load aws credentials: %w", err)
	}
	if cfg.Region == "" {
		return nil, errors.New("no region is set for the bucket, and the server has none configured")
	}
	if d.S3RoleARN != "" {
		cfg.Credentials = aws.NewCredentialsCache(stscreds.NewAssumeRoleProvider(
			sts.NewFromConfig(cfg), d.S3RoleARN,
			func(o *stscreds.AssumeRoleOptions) { o.RoleSessionName = "cert-pull" },
		))
	}

	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		if d.S3Endpoint != "" {
			o.BaseEndpoint = aws.String(d.S3Endpoint)
			o.UsePathStyle = true
		}
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	}), nil
}

func fetchPEMObject(ctx context.Context, client *s3.Client, bucket, key string) (string, error) {
	out, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)})
	if err != nil {
		return "", fmt.Errorf("could not read s3://%s/%s: %w", bucket, key, err)
	}
	defer out.Body.Close()

	body, err := io.ReadAll(io.LimitReader(out.Body, maxInlineObjectBytes+1))
	if err != nil {
		return "", fmt.Errorf("could not read s3://%s/%s: %w", bucket, key, err)
	}
	if len(body) > maxInlineObjectBytes {
		return "", fmt.Errorf("s3://%s/%s is larger than %d bytes, so it is not a pem file", bucket, key, maxInlineObjectBytes)
	}
	pemText, err := normalizePEM(string(body))
	if err != nil {
		return "", fmt.Errorf("s3://%s/%s is not a pem file", bucket, key)
	}
	return pemText, nil
}

// pullS3 installs the bucket's pair only when its fingerprint differs from the
// installed one, so the daily sweep does not churn host configs.
func (ci *certIssuer) pullS3(ctx context.Context, domain db.Domain, p *pendingOrder) error {
	p.setStage(stageFetching)
	client, err := certSourceClient(ctx, domain)
	if err != nil {
		return err
	}
	certPEM, err := fetchPEMObject(ctx, client, domain.S3Bucket, domain.S3CertObject)
	if err != nil {
		return err
	}
	keyPEM, err := fetchPEMObject(ctx, client, domain.S3Bucket, domain.S3KeyObject)
	if err != nil {
		return err
	}

	info, err := validateCertificate(certPEM, keyPEM, domain.TLD)
	if err != nil {
		return fmt.Errorf("the certificate in the bucket is not usable: %w", err)
	}
	if info.Fingerprint == domain.CertFingerprint {
		if domain.CertError != "" {
			return ci.q.SetDomainCertError(ctx, db.SetDomainCertErrorParams{ID: domain.ID, CertError: ""})
		}
		return nil
	}

	p.setStage(stageStoring)
	return ci.store(ctx, domain, certPEM, keyPEM)
}
