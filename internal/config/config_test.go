package config

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
)

func TestPrefixes(t *testing.T) {
	got := prefixes("10.42.0.0/16, 127.0.0.1,junk, ::1")
	want := []netip.Prefix{
		netip.MustParsePrefix("10.42.0.0/16"),
		netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("::1/128"),
	}
	if !slices.Equal(got, want) {
		t.Errorf("prefixes = %v, want %v", got, want)
	}
}

func TestLoad(t *testing.T) {
	t.Setenv("KIPITSPEND_ADDR", ":9090")
	c, err := Load()
	if err != nil || c.AppURL != "http://localhost:9090" {
		t.Errorf("AppURL = %q (%v), want the listen port on localhost", c.AppURL, err)
	}
	t.Setenv("KIPITSPEND_REAL_IP_HEADER", "CF-Connecting-IP")
	if _, err := Load(); err == nil {
		t.Error("a real IP header without trusted proxies was accepted")
	}
}

// Secure cookies follow the app URL's scheme unless set.
func TestCookieSecure(t *testing.T) {
	for _, tc := range []struct {
		appURL, set string
		want        bool
	}{
		{"", "", false},
		{"http://chat.example.com", "", false},
		{"https://chat.example.com", "", true},
		{"https://chat.example.com", "false", false},
		{"http://chat.example.com", "true", true},
	} {
		t.Setenv("KIPITSPEND_APP_URL", tc.appURL)
		t.Setenv("KIPITSPEND_COOKIE_SECURE", tc.set)
		if c, err := Load(); err != nil || c.CookieSecure != tc.want {
			t.Errorf("%q with %q: %v, %v", tc.appURL, tc.set, c.CookieSecure, err)
		}
	}
}

// Daily rates come from Frankfurter's public API unless the hoster names their own, or none.
func TestRatesURL(t *testing.T) {
	for v, want := range map[string]string{"": "https://api.frankfurter.dev/v2", "off": "", "http://rates:8080/v2/": "http://rates:8080/v2"} {
		t.Setenv("KIPITSPEND_RATES_URL", v)
		if c, err := Load(); err != nil || c.RatesURL != want {
			t.Errorf("%q: %q, %v", v, c.RatesURL, err)
		}
	}
	for _, v := range []string{"false", "ftp://rates", "https://"} {
		t.Setenv("KIPITSPEND_RATES_URL", v)
		if _, err := Load(); err == nil {
			t.Errorf("%q was taken", v)
		}
	}
}

func TestSMTPPort(t *testing.T) {
	if c, err := Load(); err != nil || c.SMTPPort != 587 || c.SMTPSecurity != "starttls" {
		t.Errorf("defaults: %d %q %v", c.SMTPPort, c.SMTPSecurity, err)
	}
	t.Setenv("KIPITSPEND_SMTP_PORT", "four")
	if _, err := Load(); err == nil {
		t.Error("a port that isn't a number")
	}
}

// The provider's three settings go together, and only a provider lets local sign-in go.
func TestOIDC(t *testing.T) {
	if c, err := Load(); err != nil || c.OIDCIssuer != "" || c.LocalLoginOff {
		t.Errorf("defaults: %+v %v", c, err)
	}
	t.Setenv("KIPITSPEND_LOCAL_LOGIN", "false")
	if _, err := Load(); err == nil {
		t.Error("local login off with no provider")
	}
	t.Setenv("KIPITSPEND_OIDC_ISSUER", "https://id.example.com/")
	if _, err := Load(); err == nil {
		t.Error("an issuer with no client")
	}
	t.Setenv("KIPITSPEND_OIDC_CLIENT_ID", "kipitspend")
	t.Setenv("KIPITSPEND_OIDC_CLIENT_SECRET", "secret")
	if c, err := Load(); err != nil || c.OIDCIssuer != "https://id.example.com" || !c.LocalLoginOff {
		t.Errorf("connected: %+v %v", c, err)
	}
}

// Admins need a second factor unless the setting says exactly false: a typo keeps it on.
func TestAdminMFA(t *testing.T) {
	for v, optional := range map[string]bool{"": false, "true": false, "no": false, "False": false, "false": true} {
		t.Setenv("KIPITSPEND_ADMIN_MFA", v)
		if c, err := Load(); err != nil || c.AdminMFAOptional != optional {
			t.Errorf("%q: optional %v, %v", v, c.AdminMFAOptional, err)
		}
	}
}

func TestAuditRetention(t *testing.T) {
	for v, keep := range map[string]time.Duration{"": accounts.DefaultAuditRetention, "30": 30 * 24 * time.Hour, "0": accounts.KeepAudit} {
		t.Setenv("KIPITSPEND_AUDIT_RETENTION_DAYS", v)
		if c, err := Load(); err != nil || c.AuditRetention != keep {
			t.Errorf("%q: %v, %v", v, c.AuditRetention, err)
		}
	}
	for _, v := range []string{"-1", "a year", "1y", "99999999"} {
		t.Setenv("KIPITSPEND_AUDIT_RETENTION_DAYS", v)
		if _, err := Load(); err == nil {
			t.Errorf("%q was taken", v)
		}
	}
}

func TestLoadS3(t *testing.T) {
	if c, err := Load(); err != nil || c.S3 != nil {
		t.Errorf("no endpoint: %+v, %v", c.S3, err)
	}
	t.Setenv("KIPITSPEND_S3_ENDPOINT", "http://garage:3900/")
	if _, err := Load(); err == nil {
		t.Error("a bucket without keys was accepted")
	}
	t.Setenv("KIPITSPEND_S3_ACCESS_KEY_ID", "id")
	t.Setenv("KIPITSPEND_S3_SECRET_ACCESS_KEY", "secret")
	c, err := Load()
	if err != nil || c.S3 == nil || *c.S3 != (S3{Endpoint: "http://garage:3900", Bucket: "kipitspend", AccessKeyID: "id", SecretAccessKey: "secret", Region: "us-east-1"}) {
		t.Errorf("s3 = %+v, %v", c.S3, err)
	}
}
