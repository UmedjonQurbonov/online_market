package config

import (
	"bufio"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/sms"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/telegram"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/totp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/whatsapp"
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
	want := Config{Addr: defaultAddr, DatabaseURL: "postgres://db", InternalKey: keyA, OTPSecret: keyB, SMSMinBalance: 50, OTPMaxPerIPHour: 20, OTPMaxPerDay: 500, OrdersMaxPerIPHour: 20, PlatformAdmins: map[string]totp.Key{},
		FilesDir: "var/files", FilesPublicURL: "/files/", TelegramAPI: telegram.APIURL, AdminURL: "http://app.localhost:3000"}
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

// s3 - рабочие настройки production с отдельными изменениями.
func s3(changes map[string]string) map[string]string {
	values := map[string]string{
		"APP_ENV":          "production",
		"FILES_STORAGE":    "s3",
		"FILES_PUBLIC_URL": "https://files.example",
		"S3_ENDPOINT":      "https://account.example",
		"S3_BUCKET":        "photos",
		"S3_ACCESS_KEY":    "access",
		"S3_SECRET_KEY":    "storage-secret",
	}
	maps.Copy(values, changes)
	return values
}

func TestS3Settings(t *testing.T) {
	changes := s3(map[string]string{"APP_ENV": "development"})
	cfg, err := Load(settings(changes))
	want := files.S3Settings{Endpoint: "https://account.example", Region: "auto", Bucket: "photos", AccessKey: "access", SecretKey: "storage-secret"}
	if err != nil || cfg.S3 == nil || *cfg.S3 != want || cfg.FilesPublicURL != "https://files.example" || cfg.FilesDir != "" {
		t.Errorf("config = %+v, %v", cfg, err)
	}
	changes["S3_ENDPOINT"], changes["FILES_PUBLIC_URL"] = "http://storage:7070", "http://storage:7070/photos"
	if _, err := Load(settings(changes)); err != nil {
		t.Errorf("http in development: %v", err)
	}
}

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

// production - полные настройки production с отдельными изменениями.
func production(changes map[string]string) map[string]string {
	values := s3(map[string]string{
		"SMS_PROVIDER": "oson",
		"OSON_LOGIN":   "shop",
		"OSON_TOKEN":   "sms-secret",
		"OSON_SENDER":  "Market",
	})
	maps.Copy(values, changes)
	return values
}

func TestProductionSettings(t *testing.T) {
	cfg, err := Load(settings(production(map[string]string{"SMS_MIN_BALANCE": "100"})))
	want := sms.OsonSettings{Login: "shop", Token: "sms-secret", Sender: "Market"}
	if err != nil || cfg.Oson == nil || *cfg.Oson != want || cfg.SMSMinBalance != 100 || cfg.S3 == nil {
		t.Errorf("config = %+v, %v", cfg, err)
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
		{"fake sms in production", s3(nil), "SMS_PROVIDER=fake"},
		{"fake sms, env not set", s3(map[string]string{"APP_ENV": ""}), "SMS_PROVIDER=fake"},
		{"no sms login", production(map[string]string{"OSON_LOGIN": ""}), "OSON_LOGIN"},
		{"no sms token", production(map[string]string{"OSON_TOKEN": ""}), "OSON_TOKEN"},
		{"no whatsapp phone id", settingsOf(whatsApp, "WHATSAPP_PHONE_ID", ""), "WHATSAPP_PHONE_ID"},
		{"phone number instead of id", settingsOf(whatsApp, "WHATSAPP_PHONE_ID", "+992900000001"), "WHATSAPP_PHONE_ID"},
		{"no whatsapp token", settingsOf(whatsApp, "WHATSAPP_TOKEN", ""), "WHATSAPP_TOKEN"},
		{"no whatsapp template", settingsOf(whatsApp, "WHATSAPP_TEMPLATE", ""), "WHATSAPP_TEMPLATE"},
		{"no sms sender", production(map[string]string{"OSON_SENDER": ""}), "OSON_SENDER"},
		{"zero sms balance", production(map[string]string{"SMS_MIN_BALANCE": "0"}), "SMS_MIN_BALANCE"},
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
		{"unknown files storage", map[string]string{"FILES_STORAGE": "ftp"}, "FILES_STORAGE"},
		{"no files storage in production", s3(map[string]string{"FILES_STORAGE": ""}), "FILES_STORAGE"},
		{"local files in production", s3(map[string]string{"FILES_STORAGE": "local"}), "FILES_STORAGE=local is not allowed"},
		{"no s3 endpoint", s3(map[string]string{"S3_ENDPOINT": ""}), "S3_ENDPOINT"},
		{"s3 endpoint with a path", s3(map[string]string{"S3_ENDPOINT": "https://account.example/photos"}), "S3_ENDPOINT"},
		{"plain http s3 in production", s3(map[string]string{"S3_ENDPOINT": "http://account.example"}), "S3_ENDPOINT"},
		{"no s3 bucket", s3(map[string]string{"S3_BUCKET": ""}), "S3_BUCKET"},
		{"no s3 key", s3(map[string]string{"S3_SECRET_KEY": ""}), "S3_SECRET_KEY"},
		{"no files url with s3", s3(map[string]string{"FILES_PUBLIC_URL": ""}), "FILES_PUBLIC_URL"},
		{"relative files url with s3", s3(map[string]string{"FILES_PUBLIC_URL": "/files/"}), "FILES_PUBLIC_URL"},
		{"plain http files url in production", s3(map[string]string{"FILES_PUBLIC_URL": "http://cdn.example/"}), "FILES_PUBLIC_URL"},
		{"script files url", map[string]string{"FILES_PUBLIC_URL": "javascript:alert(1)//"}, "FILES_PUBLIC_URL"},
		{"files url without scheme", map[string]string{"FILES_PUBLIC_URL": "//evil.example/"}, "FILES_PUBLIC_URL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(settings(tc.changes))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if strings.Contains(err.Error(), keyA[1:]) || strings.Contains(err.Error(), keyB[1:]) || strings.Contains(err.Error(), totpA[:16]) || strings.Contains(err.Error(), "storage-secret") || strings.Contains(err.Error(), "sms-secret") {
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

func TestTelegram(t *testing.T) {
	const token = "123456:AbCdEfGhIjKlMnOpQrStUvWx-_"
	cfg, err := Load(settings(map[string]string{"TELEGRAM_BOT_TOKEN": token, "TELEGRAM_API_URL": "http://127.0.0.1:9", "ADMIN_URL": "http://app.test/"}))
	if err != nil || cfg.TelegramToken != token || cfg.TelegramAPI != "http://127.0.0.1:9" || cfg.AdminURL != "http://app.test" {
		t.Errorf("config = %+v, %v", cfg, err)
	}
	production := func(changes map[string]string) func(string) string {
		values := s3(map[string]string{"TELEGRAM_BOT_TOKEN": token, "ADMIN_URL": "https://app.test", "SMS_PROVIDER": "oson", "OSON_LOGIN": "l", "OSON_TOKEN": "t", "OSON_SENDER": "s"})
		maps.Copy(values, changes)
		return settings(values)
	}
	if cfg, err := Load(production(nil)); err != nil || cfg.TelegramAPI != telegram.APIURL {
		t.Errorf("production: %+v, %v", cfg, err)
	}
	for name, value := range map[string]string{"TELEGRAM_BOT_TOKEN": "secret-without-colon", "TELEGRAM_API_URL": "http://127.0.0.1:9", "ADMIN_URL": ""} {
		_, err := Load(production(map[string]string{name: value}))
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

var whatsApp = map[string]string{"SMS_PROVIDER": "whatsapp", "WHATSAPP_PHONE_ID": "1055", "WHATSAPP_TOKEN": "wa-secret", "WHATSAPP_TEMPLATE": "login_code"}

// settingsOf возвращает копию values с одним изменением.
func settingsOf(values map[string]string, name, value string) map[string]string {
	changed := maps.Clone(values)
	changed[name] = value
	return changed
}

func TestTelegramCodes(t *testing.T) {
	values := s3(map[string]string{"SMS_PROVIDER": "telegram", "TELEGRAM_BOT_TOKEN": "123456:AbCdEfGhIjKlMnOpQrStUvWx-_", "ADMIN_URL": "https://app.test"})
	if cfg, err := Load(settings(values)); err != nil || !cfg.TelegramCodes || cfg.Oson != nil || cfg.WhatsApp != nil {
		t.Errorf("config = %+v, %v", cfg, err)
	}
	_, err := Load(settings(settingsOf(values, "TELEGRAM_BOT_TOKEN", "")))
	if err == nil || !strings.Contains(err.Error(), "TELEGRAM_BOT_TOKEN") {
		t.Errorf("no token: %v", err)
	}
}

func TestWhatsApp(t *testing.T) {
	cfg, err := Load(settings(s3(whatsApp)))
	want := whatsapp.Settings{PhoneID: "1055", Token: "wa-secret", Template: "login_code"}
	if err != nil || cfg.WhatsApp == nil || *cfg.WhatsApp != want || cfg.Oson != nil {
		t.Errorf("config = %+v, %v", cfg, err)
	}
}
