package main

import "testing"

func TestNormalizeS3Source(t *testing.T) {
	stored := `{"access_key_id":"id","secret_access_key":"secret"}`
	base := s3SourceReq{Bucket: "certs", CertObject: "/a/fullchain.pem", KeyObject: "a/privkey.pem", Auth: s3AuthIAM}

	tests := []struct {
		name      string
		mutate    func(*s3SourceReq)
		stored    string
		wantErr   bool
		wantCreds bool
	}{
		{name: "iam", mutate: func(r *s3SourceReq) {}},
		{name: "missing bucket", mutate: func(r *s3SourceReq) { r.Bucket = "" }, wantErr: true},
		{name: "s3 uri as bucket", mutate: func(r *s3SourceReq) { r.Bucket = "s3://certs/a" }, wantErr: true},
		{name: "missing key object", mutate: func(r *s3SourceReq) { r.KeyObject = " " }, wantErr: true},
		{name: "bad endpoint", mutate: func(r *s3SourceReq) { r.Endpoint = "minio:9000" }, wantErr: true},
		{name: "bad role", mutate: func(r *s3SourceReq) { r.RoleARN = "cert-reader" }, wantErr: true},
		{name: "unknown auth", mutate: func(r *s3SourceReq) { r.Auth = "magic" }, wantErr: true},
		{name: "keys without any", mutate: func(r *s3SourceReq) { r.Auth = s3AuthKeys }, wantErr: true},
		{name: "keys kept", mutate: func(r *s3SourceReq) { r.Auth = s3AuthKeys }, stored: stored},
		{name: "secret without id", mutate: func(r *s3SourceReq) { r.Auth = s3AuthKeys; r.SecretAccessKey = "s" }, wantErr: true},
		{name: "new keys", mutate: func(r *s3SourceReq) {
			r.Auth = s3AuthKeys
			r.AccessKeyID = "id"
			r.SecretAccessKey = "s"
		}, wantCreds: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := base
			tt.mutate(&req)
			src, creds, err := normalizeS3Source(req, tt.stored)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if src.CertObject != "a/fullchain.pem" {
				t.Errorf("cert object = %q, want the leading slash stripped", src.CertObject)
			}
			if _, ok := parseS3Credentials(creds); ok != tt.wantCreds {
				t.Errorf("creds stored = %v, want %v", ok, tt.wantCreds)
			}
		})
	}
}
