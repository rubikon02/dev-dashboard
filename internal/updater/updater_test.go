package updater

import "testing"

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest  string
		current string
		want    bool
	}{
		{"0.2.0", "0.1.0", true},
		{"v0.1.1", "0.1.0", true},
		{"1.0.0", "0.9.9", true},
		{"0.1.0", "0.1.0", false},
		{"0.0.9", "0.1.0", false},
		{"v0.1.0-beta", "0.1.0", false},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.latest, tc.current); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestPickPlatformAsset(t *testing.T) {
	var rel ghReleaseResp
	rel.Assets = []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
	}{
		{Name: "dev-dashboard-windows-amd64.exe", BrowserDownloadURL: "https://github.com/example/r/dev-dashboard.exe", Size: 10},
		{Name: "dev-dashboard-macos-arm64.zip", BrowserDownloadURL: "https://github.com/example/r/mac-arm64.zip", Size: 20},
		{Name: "dev-dashboard-linux-amd64.tar.gz", BrowserDownloadURL: "https://github.com/example/r/linux.tar.gz", Size: 30},
	}
	if n, _, _ := pickPlatformAsset(rel, "windows", "amd64"); n != "dev-dashboard-windows-amd64.exe" {
		t.Fatalf("unexpected windows asset: %q", n)
	}
	if n, _, _ := pickPlatformAsset(rel, "darwin", "arm64"); n != "dev-dashboard-macos-arm64.zip" {
		t.Fatalf("unexpected darwin asset: %q", n)
	}
	if n, _, _ := pickPlatformAsset(rel, "linux", "amd64"); n != "dev-dashboard-linux-amd64.tar.gz" {
		t.Fatalf("unexpected linux asset: %q", n)
	}
}

func TestIsTrustedDownloadURL(t *testing.T) {
	if !IsTrustedDownloadURL("https://github.com/rubikon02/dev-dashboard/releases/download/v0.2.0/app.exe") {
		t.Error("expected github.com https url to be trusted")
	}
	if IsTrustedDownloadURL("http://github.com/rubikon02/dev-dashboard/releases/download/v0.2.0/app.exe") {
		t.Error("expected http url to be rejected")
	}
	if IsTrustedDownloadURL("https://evil.example.com/app.exe") {
		t.Error("expected unknown host to be rejected")
	}
}
