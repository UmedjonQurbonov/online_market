// Package telegram присылает сотрудникам уведомления о заказах (ADR-012) и коды
// входа (ADR-014). К тому и другому подключает через бота.
package telegram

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
)

// APIURL - адрес Bot API.
const APIURL = "https://api.telegram.org"

const (
	callTimeout = 10 * time.Second
	// pollTimeout - сколько Telegram держит запрос getUpdates, если сообщений нет.
	// Дольше нельзя: некоторые сети молча теряют соединение после 10 секунд
	// простоя, и бот не отвечал бы до конца ожидания.
	pollTimeout = 5 * time.Second
)

// errNoResponse - ответа нет. Сообщение при этом могло дойти.
var errNoResponse = errors.New("telegram: no response")

// apiError - отказ Telegram.
type apiError struct {
	Method      string
	Code        int
	Description string // текст Telegram, токена в нём нет
	RetryAfter  time.Duration
}

func (e *apiError) Error() string {
	return fmt.Sprintf("telegram: %s: %d %s", e.Method, e.Code, e.Description)
}

// unreachable - сотрудник заблокировал бота или удалил аккаунт: повторять незачем.
func (e *apiError) unreachable() bool {
	return e.Code == 403 || e.Code == 400 && strings.Contains(e.Description, "chat not found")
}

// Client вызывает Bot API. Токен передаётся только в адресе запроса, поэтому ни
// одна ошибка адреса не содержит.
type Client struct {
	base string
	http *http.Client
}

// NewClient создаёт клиента. apiURL - APIURL, в тестах и разработке - заглушка.
func NewClient(token, apiURL string) *Client {
	return &Client{base: apiURL + "/bot" + token + "/", http: &http.Client{
		// Перенаправление унесло бы токен на другой адрес.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// username возвращает имя бота без @.
func (c *Client) username(ctx context.Context) (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	if err := c.call(ctx, callTimeout, "getMe", nil, &me); err != nil {
		return "", err
	}
	if me.Username == "" {
		return "", errors.New("telegram: bot has no username")
	}
	return me.Username, nil
}

// send отправляет текст без разметки: имя магазина не нужно экранировать.
// Кнопок может не быть (nil).
func (c *Client) send(ctx context.Context, chatID int64, text string, buttons markup) error {
	_, err := c.sendNamed(ctx, chatID, text, buttons)
	return err
}

// sendNamed отправляет то же и возвращает имя получателя.
func (c *Client) sendNamed(ctx context.Context, chatID int64, text string, buttons markup) (string, error) {
	params := map[string]any{
		"chat_id": chatID, "text": text, "link_preview_options": map[string]bool{"is_disabled": true},
	}
	if buttons != nil {
		params["reply_markup"] = buttons
	}
	var sent struct {
		Chat struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Username  string `json:"username"`
		} `json:"chat"`
	}
	err := c.call(ctx, callTimeout, "sendMessage", params, &sent)
	return displayName(sent.Chat.FirstName, sent.Chat.LastName, sent.Chat.Username), err
}

// contact - номер, которым поделились кнопкой или из записной книжки.
type contact struct {
	Phone  string `json:"phone_number"`
	UserID int64  `json:"user_id"` // чей это номер
}

type update struct {
	ID      int64 `json:"update_id"`
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		Contact *contact `json:"contact"`
		From    struct {
			ID        int64  `json:"id"`
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Username  string `json:"username"`
		} `json:"from"`
	} `json:"message"`
}

// updates ждёт новые сообщения боту. offset подтверждает все, что раньше него.
func (c *Client) updates(ctx context.Context, offset int64) ([]update, error) {
	var list []update
	err := c.call(ctx, pollTimeout+callTimeout, "getUpdates", map[string]any{
		"offset": offset, "timeout": int(pollTimeout.Seconds()), "allowed_updates": []string{"message"},
	}, &list)
	return list, err
}

func (c *Client) call(ctx context.Context, timeout time.Duration, method string, params, result any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	body := []byte("{}")
	if params != nil {
		var err error
		if body, err = json.Marshal(params); err != nil {
			return fmt.Errorf("telegram: encode %s: %w", method, err)
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+method, bytes.NewReader(body))
	if err != nil {
		return errors.New("telegram: cannot build request") // err содержит адрес с токеном
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return errNoResponse // и эта ошибка тоже
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return errNoResponse
	}
	var reply struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if json.Unmarshal(data, &reply) != nil {
		return &apiError{Method: method, Code: response.StatusCode, Description: "response is not JSON"}
	}
	if !reply.OK {
		return &apiError{
			Method: method, Code: reply.ErrorCode, Description: reply.Description,
			RetryAfter: time.Duration(reply.Parameters.RetryAfter) * time.Second,
		}
	}
	if result != nil && json.Unmarshal(reply.Result, result) != nil {
		return fmt.Errorf("telegram: unexpected result of %s", method)
	}
	return nil
}
