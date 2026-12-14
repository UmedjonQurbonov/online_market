package config

import (
	"bufio"
	"maps"
	"os"
	"strings"
	"testing"
)

const (
	keyA = "a123456789abcdef0123456789abcdef"
	keyB = "b123456789abcdef0123456789abcdef"
)

// settings возвращает рабочие настройки с отдельными изменениями.
func settings(changes map[string]string) func(string) string {
	values := map[string]string{
		"APP_ENV":          "development",
		"DATABASE_URL":     "postgres://db",
		"API_INTERNAL_KEY": keyA,
		"OTP_SECRET":       keyB,
		"SMS_PROVIDER":     "fake",
	}
	maps.Copy(values, changes)
	return func(name string) string { return values[name] }
}

func TestLoad(t *testing.T) {
	cfg, err := Load(settings(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Addr: defaultAddr, DatabaseURL: "postgres://db", InternalKey: keyA, OTPSecret: keyB, OTPMaxPerIPHour: 20, OTPMaxPerDay: 500}
	if cfg != want {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}
}

func TestLimitsCanBeChanged(t *testing.T) {
	cfg, err := Load(settings(map[string]string{"OTP_MAX_PER_IP_HOUR": "7", "OTP_MAX_PER_DAY": "1000"}))
	if err != nil || cfg.OTPMaxPerIPHour != 7 || cfg.OTPMaxPerDay != 1000 {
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
		{"negative ip limit", map[string]string{"OTP_MAX_PER_IP_HOUR": "-1"}, "OTP_MAX_PER_IP_HOUR"},
		{"daily limit is not a number", map[string]string{"OTP_MAX_PER_DAY": "many"}, "OTP_MAX_PER_DAY"},
		{"no sms provider", map[string]string{"SMS_PROVIDER": ""}, "SMS_PROVIDER"},
		{"unknown sms provider", map[string]string{"SMS_PROVIDER": "real"}, "SMS_PROVIDER"},
		{"fake sms in production", map[string]string{"APP_ENV": "production"}, "SMS_PROVIDER=fake"},
		{"fake sms, env not set", map[string]string{"APP_ENV": ""}, "SMS_PROVIDER=fake"},
		{"dev internal key in production", map[string]string{"APP_ENV": "production", "API_INTERNAL_KEY": "dev-" + keyA}, "API_INTERNAL_KEY"},
		{"dev otp secret in production", map[string]string{"APP_ENV": "production", "OTP_SECRET": "dev-" + keyB}, "OTP_SECRET"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(settings(tc.changes))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if strings.Contains(err.Error(), keyA[1:]) || strings.Contains(err.Error(), keyB[1:]) {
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
