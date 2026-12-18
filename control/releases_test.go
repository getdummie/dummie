package main

import "testing"

func TestBuildVersion(t *testing.T) {
	defer func(v string) { version = v }(version)
	for in, want := range map[string]string{
		"dev":        "dev",
		"":           "dev",
		"0.0.63":     "v0.0.63",
		"v0.0.63":    "v0.0.63",
		"0.0.63-dev": "v0.0.63-dev",
	} {
		version = in
		if got := buildVersion(); got != want {
			t.Errorf("buildVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v0.0.64", "v0.0.63", 1, true},
		{"0.1.0", "v0.0.99", 1, true},
		{"v0.0.63", "0.0.63", 0, true},
		{"v0.0.63-rc.1", "v0.0.63", -1, true},
		{"v0.0.63-rc.2", "v0.0.63-rc.10", -1, true},
		{"v0.0.63+build", "v0.0.63", 0, true},
		{"preflight", "v0.0.63", 0, false},
	}
	for _, c := range cases {
		got, ok := compareVersions(c.a, c.b)
		if got != c.want || ok != c.ok {
			t.Errorf("compareVersions(%q, %q) = %d, %v; want %d, %v", c.a, c.b, got, ok, c.want, c.ok)
		}
	}
}

func payload(update string, versions ...string) *updatesPayload {
	p := &updatesPayload{}
	for _, v := range versions {
		p.Releases = append(p.Releases, releaseDTO{Version: v})
	}
	if update != "" {
		p.Update = &struct {
			ReleaseVersion string `json:"release_version"`
			ReleaseDate    string `json:"release_date"`
			URL            string `json:"url"`
			Description    string `json:"description"`
		}{ReleaseVersion: update}
	}
	return p
}

func TestBuildReleasesResponse(t *testing.T) {
	res := buildReleasesResponse("v0.0.62", payload("v0.0.64", "v0.0.64", "v0.0.63", "v0.0.62"))
	if res.Update == nil || res.Update.Version != "v0.0.64" || len(res.Releases) != 2 {
		t.Fatalf("behind: got update %+v and %d releases", res.Update, len(res.Releases))
	}

	res = buildReleasesResponse("v0.0.64", payload("v0.0.64", "v0.0.64", "v0.0.63"))
	if res.Update != nil || len(res.Releases) != 1 || res.Releases[0].Version != "v0.0.64" {
		t.Fatalf("current: got update %+v and releases %+v", res.Update, res.Releases)
	}

	res = buildReleasesResponse("v0.0.63-dev", payload("v0.0.64", "v0.0.64", "v0.0.63"))
	if res.Update != nil || len(res.Releases) != 1 {
		t.Fatalf("dev: got update %+v and %d releases", res.Update, len(res.Releases))
	}

	res = buildReleasesResponse("v0.0.63", nil)
	if !res.Enabled || res.Update != nil || len(res.Releases) != 0 {
		t.Fatalf("no cache: got %+v", res)
	}
}
