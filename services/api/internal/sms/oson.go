package sms

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// OsonURL - адрес API OsonSMS.
const OsonURL = "https://api.osonsms.com"

const (
	osonTimeout  = 10 * time.Second // на одну попытку; документация допускает 20
	osonAttempts = 2
	// osonDuplicate - сообщение с таким txn_id уже принято.
	osonDuplicate = 108
)

// OsonSettings - доступ к OsonSMS.
type OsonSettings struct {
	Login  string
	Token  string
	Sender string // имя отправителя, согласованное с OsonSMS
}

// Oson отправляет SMS через OsonSMS (протокол 2.0.2).
//
// Параметры передаются только в адресе запроса, в том числе номер и текст с
// кодом. Поэтому ни одна ошибка не содержит адреса запроса и ответа сервера.
type Oson struct {
	settings OsonSettings
	url      string
	client   *http.Client
}

// NewOson создаёт провайдера. baseURL - OsonURL, в тестах - адрес заглушки.
func NewOson(settings OsonSettings, baseURL string) *Oson {
	return &Oson{settings: settings, url: baseURL, client: &http.Client{
		Timeout: osonTimeout,
		// Перенаправление унесло бы токен и код на другой адрес.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// osonError - ошибка с кодом из документации, без текста сервера.
type osonError struct{ status, code int }

func (e osonError) Error() string {
	return fmt.Sprintf("osonsms: HTTP %d, code %d", e.status, e.code)
}

// errOsonUnavailable - ответа нет. Запрос мог дойти, повтор с тем же txn_id
// второе сообщение не отправит.
var errOsonUnavailable = errors.New("osonsms: no response")

// Send отправляет сообщение. OsonSMS не хранит его текст: is_confidential.
func (o *Oson) Send(ctx context.Context, phone, text string) error {
	id := make([]byte, 16)
	rand.Read(id) // не возвращает ошибку: при сбое программа завершается
	params := url.Values{
		"from":            {o.settings.Sender},
		"phone_number":    {strings.TrimPrefix(phone, "+")},
		"msg":             {text},
		"txn_id":          {hex.EncodeToString(id)},
		"is_confidential": {"true"},
	}
	var err error
	for range osonAttempts {
		err = o.get(ctx, "/sendsms_v1.php", params, nil)
		var failure osonError
		if errors.As(err, &failure) && failure.code == osonDuplicate {
			return nil // первая попытка дошла, потерялся только ответ
		}
		if !errors.Is(err, errOsonUnavailable) || ctx.Err() != nil {
			return err
		}
	}
	return err
}

// Balance возвращает остаток на счёте.
func (o *Oson) Balance(ctx context.Context) (float64, error) {
	var reply struct {
		Balance json.RawMessage `json:"balance"`
	}
	if err := o.get(ctx, "/check_balance.php", url.Values{}, &reply); err != nil {
		return 0, err
	}
	// Документация не говорит, число это или строка.
	balance, err := strconv.ParseFloat(strings.Trim(string(reply.Balance), `"`), 64)
	if err != nil {
		return 0, errors.New("osonsms: unexpected balance format")
	}
	return balance, nil
}

func (o *Oson) get(ctx context.Context, path string, params url.Values, reply any) error {
	params.Set("login", o.settings.Login)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, o.url+path+"?"+params.Encode(), nil)
	if err != nil {
		return errors.New("osonsms: cannot build request")
	}
	request.Header.Set("Authorization", "Bearer "+o.settings.Token)
	response, err := o.client.Do(request)
	if err != nil {
		return errOsonUnavailable // err содержит полный адрес запроса
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return errOsonUnavailable
	}
	var failure struct {
		Error *struct {
			Code json.RawMessage `json:"code"`
		} `json:"error"`
	}
	parsed := json.Unmarshal(body, &failure) == nil
	if parsed && failure.Error != nil || response.StatusCode/100 != 2 {
		code := 0
		if failure.Error != nil {
			code, _ = strconv.Atoi(strings.Trim(string(failure.Error.Code), `"`))
		}
		return osonError{response.StatusCode, code}
	}
	if !parsed {
		return errors.New("osonsms: response is not JSON")
	}
	if reply != nil && json.Unmarshal(body, reply) != nil {
		return errors.New("osonsms: unexpected response")
	}
	return nil
}
