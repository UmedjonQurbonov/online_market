// Package whatsapp отправляет коды входа через WhatsApp Cloud API (ADR-013).
package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
)

// APIURL - адрес Graph API вместе с версией.
const APIURL = "https://graph.facebook.com/v27.0"

const (
	timeout = 10 * time.Second
	// templateLang - язык шаблона. Таджикского в WhatsApp нет, поэтому русский
	// получают все.
	templateLang = "ru"
)

// Settings - доступ к номеру компании.
type Settings struct {
	PhoneID  string // Phone number ID из настроек приложения Meta, не сам номер
	Token    string // постоянный токен системного пользователя
	Template string // название одобренного шаблона категории Authentication
}

// Client отправляет коды. Реализует otp.Sender.
type Client struct {
	settings Settings
	url      string
	http     *http.Client
}

// NewClient создаёт клиента. baseURL - APIURL, в тестах - адрес заглушки.
func NewClient(settings Settings, baseURL string) *Client {
	return &Client{settings: settings, url: baseURL, http: &http.Client{
		Timeout: timeout,
		// Перенаправление унесло бы токен и код на другой адрес.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// apiError - отказ Meta. Текста ответа в нём нет: он может повторять номер.
type apiError struct{ status, code int }

func (e apiError) Error() string { return fmt.Sprintf("whatsapp: HTTP %d, code %d", e.status, e.code) }

type parameter struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type component struct {
	Type       string      `json:"type"`
	SubType    string      `json:"sub_type,omitempty"`
	Index      string      `json:"index,omitempty"`
	Parameters []parameter `json:"parameters"`
}

// SendCode отправляет код шаблоном: другой текст в WhatsApp запрещён. Успех
// значит, что Meta приняла сообщение. Есть ли у номера WhatsApp, она сообщает
// позже и только через webhook.
//
// Повторной попытки нет: у запроса нет ключа от двойной отправки.
func (c *Client) SendCode(ctx context.Context, phone, code string, _ otp.Lang) error {
	value := []parameter{{Type: "text", Text: code}}
	body, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                strings.TrimPrefix(phone, "+"),
		"type":              "template",
		"template": map[string]any{
			"name":     c.settings.Template,
			"language": map[string]string{"code": templateLang},
			// Код нужен дважды: в тексте и для кнопки «Копировать».
			"components": []component{{Type: "body", Parameters: value}, {Type: "button", SubType: "url", Index: "0", Parameters: value}},
		},
	})
	if err != nil {
		return fmt.Errorf("whatsapp: encode: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/"+c.settings.PhoneID+"/messages", bytes.NewReader(body))
	if err != nil {
		return errors.New("whatsapp: cannot build request")
	}
	request.Header.Set("Authorization", "Bearer "+c.settings.Token)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return errors.New("whatsapp: no response")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return errors.New("whatsapp: no response")
	}
	var reply struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
		Error struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	parsed := json.Unmarshal(data, &reply) == nil
	if response.StatusCode/100 != 2 || reply.Error.Code != 0 {
		return apiError{response.StatusCode, reply.Error.Code}
	}
	if !parsed || len(reply.Messages) == 0 {
		return errors.New("whatsapp: unexpected response")
	}
	return nil
}
