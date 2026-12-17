// Package config читает настройки API из переменных окружения.
package config

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/sms"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/telegram"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/totp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/whatsapp"
)

const (
	defaultAddr     = "127.0.0.1:8090"
	defaultFilesDir = "var/files" // только в разработке
	minSecretLength = 32
	// devPrefix отмечает секреты из .env.example. Они лежат в публичном
	// репозитории, поэтому в production не принимаются.
	devPrefix = "dev-"
)

// Config - проверенные настройки API.
type Config struct {
	Addr        string
	DatabaseURL string
	InternalKey string
	OTPSecret   string
	// Oson - отправка SMS через OsonSMS. nil - OsonSMS не используется.
	Oson *sms.OsonSettings
	// WhatsApp - отправка кодов через WhatsApp вместо SMS. nil - не используется.
	WhatsApp *whatsapp.Settings
	// TelegramCodes - отправка кодов через бота вместо SMS.
	TelegramCodes bool
	// SMSMinBalance - остаток на счёте OsonSMS в сомони, ниже которого API
	// сообщает об ошибке: без SMS никто не войдёт.
	SMSMinBalance int32
	// TelegramToken - токен бота: уведомления о заказах и, если включены, коды
	// входа. Пусто - бота нет.
	TelegramToken string
	// TelegramAPI - адрес Bot API, другой только в разработке.
	TelegramAPI string
	// AdminURL - адрес админки для ссылок в уведомлениях, без / в конце.
	AdminURL string
	// Лимиты отправки SMS с кодами.
	OTPMaxPerIPHour int32
	OTPMaxPerDay    int32
	// OrdersMaxPerIPHour - заказов с одного IP за час в одном магазине.
	OrdersMaxPerIPHour int32
	// PlatformAdmins - ключи приложений-аутентификаторов по номерам супер-админов.
	PlatformAdmins map[string]totp.Key
	// Production включает логи в JSON.
	Production bool
	// SentryDSN - куда отправлять ошибки, Version - версия в отчётах. Пусто -
	// ошибки остаются только в логе.
	SentryDSN string
	Version   string
	// S3 - хранилище файлов в production. nil - файлы лежат в FilesDir.
	S3 *files.S3Settings
	// FilesDir - каталог локального хранилища файлов (ADR-008).
	FilesDir string
	// FilesPublicURL - начало адреса файлов для браузера.
	FilesPublicURL string
}

// Load читает и проверяет настройки. Без APP_ENV действуют правила production:
// забытая переменная не должна ослаблять защиту. Ошибки не содержат секретов.
func Load(getenv func(string) string) (Config, error) {
	production := true
	switch env := getenv("APP_ENV"); env {
	case "", "production":
	case "development":
		production = false
	default:
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", env)
	}

	cfg := Config{Addr: getenv("API_ADDR"), DatabaseURL: getenv("DATABASE_URL"),
		Production: production, SentryDSN: getenv("SENTRY_DSN"), Version: getenv("VERSION")}
	if cfg.Addr == "" {
		cfg.Addr = defaultAddr
	}

	var err error
	if cfg.InternalKey, err = secret(getenv, "API_INTERNAL_KEY", production); err != nil {
		return Config{}, err
	}
	if cfg.OTPSecret, err = secret(getenv, "OTP_SECRET", production); err != nil {
		return Config{}, err
	}
	if cfg.InternalKey == cfg.OTPSecret {
		return Config{}, errors.New("API_INTERNAL_KEY and OTP_SECRET must differ")
	}

	if cfg.OTPMaxPerIPHour, err = limit(getenv, "OTP_MAX_PER_IP_HOUR", 20); err != nil {
		return Config{}, err
	}
	if cfg.OTPMaxPerDay, err = limit(getenv, "OTP_MAX_PER_DAY", 500); err != nil {
		return Config{}, err
	}

	if cfg.OrdersMaxPerIPHour, err = limit(getenv, "ORDERS_MAX_PER_IP_HOUR", 20); err != nil {
		return Config{}, err
	}

	if cfg.PlatformAdmins, err = platformAdmins(getenv("PLATFORM_ADMINS")); err != nil {
		return Config{}, err
	}

	if err := filesSettings(&cfg, getenv, production); err != nil {
		return Config{}, err
	}

	if err := smsSettings(&cfg, getenv, production); err != nil {
		return Config{}, err
	}
	if err := telegramSettings(&cfg, getenv, production); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// telegramToken - "номер бота:ключ".
var telegramToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]{20,}$`)

// telegramSettings читает настройки бота. Без токена уведомления выключены.
func telegramSettings(cfg *Config, getenv func(string) string, production bool) error {
	cfg.TelegramToken, cfg.TelegramAPI = getenv("TELEGRAM_BOT_TOKEN"), telegram.APIURL
	cfg.AdminURL = strings.TrimSuffix(getenv("ADMIN_URL"), "/")
	if cfg.AdminURL == "" && !production {
		cfg.AdminURL = "http://app.localhost:3000"
	}
	if cfg.TelegramToken == "" {
		return nil
	}
	if !telegramToken.MatchString(cfg.TelegramToken) {
		return errors.New("TELEGRAM_BOT_TOKEN must look like 123456:ABC... (see @BotFather)")
	}
	if api := getenv("TELEGRAM_API_URL"); api != "" {
		if production {
			return errors.New("TELEGRAM_API_URL is for local work only: the bot token would go to another server")
		}
		cfg.TelegramAPI = api
	}
	if !isURL(cfg.AdminURL, production) {
		return fmt.Errorf("ADMIN_URL must start with https://, got %q", cfg.AdminURL)
	}
	return nil
}

// smsSettings читает, как отправлять коды входа. fake печатает коды входа в лог,
// поэтому в production запрещён.
func smsSettings(cfg *Config, getenv func(string) string, production bool) error {
	switch provider := getenv("SMS_PROVIDER"); provider {
	case "fake":
		if production {
			return errors.New("SMS_PROVIDER=fake is not allowed in production: it prints login codes")
		}
	case "oson":
		oson := sms.OsonSettings{Login: getenv("OSON_LOGIN"), Token: getenv("OSON_TOKEN"), Sender: getenv("OSON_SENDER")}
		for name, value := range map[string]string{"OSON_LOGIN": oson.Login, "OSON_TOKEN": oson.Token, "OSON_SENDER": oson.Sender} {
			if value == "" {
				return fmt.Errorf("%s is not set", name)
			}
		}
		cfg.Oson = &oson
	case "whatsapp":
		settings := whatsapp.Settings{PhoneID: getenv("WHATSAPP_PHONE_ID"), Token: getenv("WHATSAPP_TOKEN"), Template: getenv("WHATSAPP_TEMPLATE")}
		if !digits.MatchString(settings.PhoneID) {
			return errors.New("WHATSAPP_PHONE_ID must be the Phone number ID from Meta, digits only")
		}
		if settings.Token == "" {
			return errors.New("WHATSAPP_TOKEN is not set")
		}
		if settings.Template == "" {
			return errors.New("WHATSAPP_TEMPLATE is not set")
		}
		cfg.WhatsApp = &settings
	case "telegram":
		if getenv("TELEGRAM_BOT_TOKEN") == "" {
			return errors.New("SMS_PROVIDER=telegram needs TELEGRAM_BOT_TOKEN (see @BotFather)")
		}
		cfg.TelegramCodes = true
	default:
		return fmt.Errorf("SMS_PROVIDER must be fake, oson, whatsapp or telegram, got %q", provider)
	}
	var err error
	cfg.SMSMinBalance, err = limit(getenv, "SMS_MIN_BALANCE", 50)
	return err
}

// limit читает положительное число. Ноль не означает «без лимита»: отключить
// защиту настройкой нельзя.
func limit(getenv func(string) string, name string, fallback int32) (int32, error) {
	value := getenv(name)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(value, 10, 32)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive number, got %q", name, value)
	}
	return int32(n), nil
}

// platformAdmins читает пары номер:ключ через запятую. Пустой список - вход
// супер-админа закрыт. Ошибка указывает порядковый номер пары, а не значение.
func platformAdmins(value string) (map[string]totp.Key, error) {
	admins := map[string]totp.Key{}
	if value == "" {
		return admins, nil
	}
	used := map[string]bool{}
	for i, pair := range strings.Split(value, ",") {
		number, encoded, _ := strings.Cut(pair, ":")
		number, err := phone.Normalize(number)
		if err != nil {
			return nil, fmt.Errorf("PLATFORM_ADMINS: entry %d: %w", i+1, err)
		}
		key, err := totp.ParseKey(encoded)
		if err != nil {
			return nil, fmt.Errorf("PLATFORM_ADMINS: entry %d: %w", i+1, err)
		}
		if admins[number] != nil || used[string(key)] {
			return nil, fmt.Errorf("PLATFORM_ADMINS: entry %d repeats a phone or a key", i+1)
		}
		admins[number] = key
		used[string(key)] = true
	}
	return admins, nil
}

func secret(getenv func(string) string, name string, production bool) (string, error) {
	value := getenv(name)
	if len(value) < minSecretLength {
		return "", fmt.Errorf("%s must be at least %d bytes (see .env.example)", name, minSecretLength)
	}
	if production && strings.HasPrefix(value, devPrefix) {
		return "", fmt.Errorf("%s from .env.example is not allowed in production (set APP_ENV=development for local work)", name)
	}
	return value, nil
}

// filesSettings читает настройки хранилища файлов. FILES_STORAGE=local - каталог
// на диске, только в разработке; s3 - бакет, из которого файлы берёт браузер.
func filesSettings(cfg *Config, getenv func(string) string, production bool) error {
	publicURL := getenv("FILES_PUBLIC_URL")
	storage := getenv("FILES_STORAGE")
	if storage == "" && !production {
		storage = "local"
	}
	switch storage {
	case "local":
		if production {
			return errors.New("FILES_STORAGE=local is not allowed in production: photos would be lost with the server")
		}
		if cfg.FilesDir = getenv("FILES_DIR"); cfg.FilesDir == "" {
			cfg.FilesDir = defaultFilesDir
		}
		if publicURL == "" {
			publicURL = "/files/"
		}
	case "s3":
		s3 := files.S3Settings{
			Endpoint:  getenv("S3_ENDPOINT"),
			Region:    getenv("S3_REGION"),
			Bucket:    getenv("S3_BUCKET"),
			AccessKey: getenv("S3_ACCESS_KEY"),
			SecretKey: getenv("S3_SECRET_KEY"),
		}
		if s3.Region == "" {
			s3.Region = "auto" // Cloudflare R2
		}
		if !isURL(s3.Endpoint, production) || strings.Count(s3.Endpoint, "/") != 2 {
			return errors.New("S3_ENDPOINT must be https://host without a path")
		}
		for name, value := range map[string]string{"S3_BUCKET": s3.Bucket, "S3_ACCESS_KEY": s3.AccessKey, "S3_SECRET_KEY": s3.SecretKey} {
			if value == "" {
				return fmt.Errorf("%s is not set", name)
			}
		}
		if !isURL(publicURL, production) {
			return fmt.Errorf("FILES_PUBLIC_URL must start with https://, got %q", publicURL)
		}
		cfg.S3 = &s3
	default:
		return fmt.Errorf("FILES_STORAGE must be local or s3, got %q", storage)
	}
	// Относительный адрес - только с корня сайта, а не //чужой-сайт.
	local := strings.HasPrefix(publicURL, "/") && !strings.HasPrefix(publicURL, "//")
	if !local && !isURL(publicURL, production) {
		return fmt.Errorf("FILES_PUBLIC_URL must start with / or https://, got %q", publicURL)
	}
	cfg.FilesPublicURL = publicURL
	return nil
}

// isURL допускает http:// только в разработке.
func isURL(value string, production bool) bool {
	return strings.HasPrefix(value, "https://") || !production && strings.HasPrefix(value, "http://")
}
