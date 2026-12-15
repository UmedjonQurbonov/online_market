package config

import (
	"bufio"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/totp"
)

const (
	keyA = "a123456789abcdef0123456789abcdef"
	keyB = "b123456789abcdef0123456789abcdef"

	totpA = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	totpB = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
)

// settings возвращает рабочие настройки с отдельными изменениями.
func settings(changes map[string]string) func(string) string {
	values := map[string]string{
		"APP_ENV":          "development",
		"DATABASE_URL":     "postgres://db",
		"API_INTERNAL_KEY": keyA,
		"OTP_SECRET":       keyB,
		"SMS_PROVIDER":     "fake",
		"FILES_DIR":        "var/files",
	}
	maps.Copy(values, changes)
	return func(name string) string { return values[name] }
}

func TestLoad(t *testing.T) {
	cfg, err := Load(settings(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Addr: defaultAddr, DatabaseURL: "postgres://db", InternalKey: keyA, OTPSecret: keyB, OTPMaxPerIPHour: 20, OTPMaxPerDay: 500, OrdersMaxPerIPHour: 20, PlatformAdmins: map[string]totp.Key{},
		FilesDir: "var/files", FilesPublicURL: "/files/"}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}
}

func TestLimitsCanBeChanged(t *testing.T) {
	cfg, err := Load(settings(map[string]string{"OTP_MAX_PER_IP_HOUR": "7", "OTP_MAX_PER_DAY": "1000", "ORDERS_MAX_PER_IP_HOUR": "30"}))
	if err != nil || cfg.OTPMaxPerIPHour != 7 || cfg.OTPMaxPerDay != 1000 || cfg.OrdersMaxPerIPHour != 30 {
		t.Errorf("config = %+v, %v", cfg, err)
	}
}

func TestPlatformAdmins(t *testing.T) {
	cfg, err := Load(settings(map[string]string{
		"PLATFORM_ADMINS": "+992900000001:" + totpA + ", 900 00-00-02:" + strings.ToLower(totpB),
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.PlatformAdmins) != 2 || string(cfg.PlatformAdmins["+992900000001"]) != "12345678901234567890" || len(cfg.PlatformAdmins["+992900000002"]) != 20 {
		t.Errorf("%d admins are read incorrectly", len(cfg.PlatformAdmins))
	}
}

var absoluteDir = filepath.Join(os.TempDir(), "files")

func TestFilesSettings(t *testing.T) {
	if cfg, err := Load(settings(map[string]string{"FILES_DIR": ""})); err != nil || cfg.FilesDir != defaultFilesDir {
		t.Errorf("default dir: %q, %v", cfg.FilesDir, err)
	}
	for _, url := range []string{"/files/", "https://cdn.example/market/", "http://127.0.0.1:9000/"} {
		cfg, err := Load(settings(map[string]string{"FILES_PUBLIC_URL": url}))
		if err != nil || cfg.FilesPublicURL != url {
			t.Errorf("%s: %+v, %v", url, cfg.FilesPublicURL, err)
		}
	}
}

func TestLoadRejects(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changes map[string]string
		want    string
	}{
		{"unknown env", map[string]string{"APP_ENV": "prod"}, "APP_ENV"},
		{"no internal key", map[string]string{"API_INTERNAL_KEY": ""}, "API_INTERNAL_KEY"},
		{"short internal key", map[string]string{"API_INTERNAL_KEY": keyA[1:]}, "API_INTERNAL_KEY"},
		{"no otp secret", map[string]string{"OTP_SECRET": ""}, "OTP_SECRET"},
		{"short otp secret", map[string]string{"OTP_SECRET": keyB[1:]}, "OTP_SECRET"},
		{"same secrets", map[string]string{"OTP_SECRET": keyA}, "must differ"},
		{"zero ip limit", map[string]string{"OTP_MAX_PER_IP_HOUR": "0"}, "OTP_MAX_PER_IP_HOUR"},
		{"zero order limit", map[string]string{"ORDERS_MAX_PER_IP_HOUR": "0"}, "ORDERS_MAX_PER_IP_HOUR"},
		{"negative ip limit", map[string]string{"OTP_MAX_PER_IP_HOUR": "-1"}, "OTP_MAX_PER_IP_HOUR"},
		{"daily limit is not a number", map[string]string{"OTP_MAX_PER_DAY": "many"}, "OTP_MAX_PER_DAY"},
		{"no sms provider", map[string]string{"SMS_PROVIDER": ""}, "SMS_PROVIDER"},
		{"unknown sms provider", map[string]string{"SMS_PROVIDER": "real"}, "SMS_PROVIDER"},
		{"fake sms in production", map[string]string{"APP_ENV": "production", "FILES_DIR": absoluteDir}, "SMS_PROVIDER=fake"},
		{"fake sms, env not set", map[string]string{"APP_ENV": "", "FILES_DIR": absoluteDir}, "SMS_PROVIDER=fake"},
		{"dev internal key in production", map[string]string{"APP_ENV": "production", "API_INTERNAL_KEY": "dev-" + keyA}, "API_INTERNAL_KEY"},
		{"dev otp secret in production", map[string]string{"APP_ENV": "production", "OTP_SECRET": "dev-" + keyB}, "OTP_SECRET"},
		{"admin without key", map[string]string{"PLATFORM_ADMINS": "+992900000001"}, "entry 1"},
		{"admin with empty key", map[string]string{"PLATFORM_ADMINS": "+992900000001:"}, "entry 1"},
		{"admin with short key", map[string]string{"PLATFORM_ADMINS": "+992900000001:" + totpA[:16]}, "entry 1"},
		{"admin with bad key", map[string]string{"PLATFORM_ADMINS": "+992900000001:" + totpA[:31] + "1"}, "entry 1"},
		{"admin with bad phone", map[string]string{"PLATFORM_ADMINS": "123:" + totpA}, "entry 1"},
		{"trailing comma", map[string]string{"PLATFORM_ADMINS": "+992900000001:" + totpA + ","}, "entry 2"},
		{"same admin twice", map[string]string{"PLATFORM_ADMINS": "+992900000001:" + totpA + ",900000001:" + totpB}, "entry 2 repeats"},
		{"same key twice", map[string]string{"PLATFORM_ADMINS": "+992900000001:" + totpA + ",900000002:" + totpA}, "entry 2 repeats"},
		{"no files dir in production", map[string]string{"APP_ENV": "production", "FILES_DIR": ""}, "FILES_DIR must be an absolute path"},
		{"relative files dir in production", map[string]string{"APP_ENV": "production"}, "FILES_DIR must be an absolute path"},
		{"script files url", map[string]string{"FILES_PUBLIC_URL": "javascript:alert(1)//"}, "FILES_PUBLIC_URL"},
		{"files url without scheme", map[string]string{"FILES_PUBLIC_URL": "//evil.example/"}, "FILES_PUBLIC_URL"},
		{"plain http files url in production", map[string]string{"APP_ENV": "production", "FILES_DIR": absoluteDir, "FILES_PUBLIC_URL": "http://cdn.example/"}, "FILES_PUBLIC_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(settings(tc.changes))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if strings.Contains(err.Error(), keyA[1:]) || strings.Contains(err.Error(), keyB[1:]) || strings.Contains(err.Error(), totpA[:16]) {
				t.Errorf("error contains a secret: %v", err)
			}
		})
	}
}

// .env.example подходит для разработки, а его секреты отмечены как непригодные
// для production.
func TestExampleSettings(t *testing.T) {
	file, err := os.Open("../../../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	example := map[string]string{}
	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		if name, value, ok := strings.Cut(scanner.Text(), "="); ok {
			example[name] = value
		}
	}
	if _, err := Load(func(name string) string { return example[name] }); err != nil {
		t.Errorf("development: %v", err)
	}
	for _, name := range []string{"API_INTERNAL_KEY", "OTP_SECRET"} {
		if !strings.HasPrefix(example[name], devPrefix) {
			t.Errorf("%s in .env.example must start with %q", name, devPrefix)
		}
	}
}
