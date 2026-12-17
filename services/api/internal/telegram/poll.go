package telegram

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	maxName  = 100
	maxPause = time.Minute
	// alarmAfter - столько неудачных опросов подряд уже не похожи на обрыв связи
	// или замену версии, и о них приходит оповещение. Следующее - не чаще
	// alarmRepeat.
	alarmAfter  = 10
	alarmRepeat = time.Hour
)

// Run принимает сообщения боту, пока не завершится ctx. Если бота опрашивает и
// другой процесс, Telegram отказывает одному из них, и он пробует позже.
func (s *Service) Run(ctx context.Context) {
	if s.bot == nil {
		return
	}
	var offset int64
	var failures int
	var alarmed time.Time
	for {
		next, err := s.poll(ctx, offset)
		offset = next
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			failures = 0
			continue
		}
		if failures++; failures >= alarmAfter && time.Since(alarmed) >= alarmRepeat {
			alarmed = time.Now()
			slog.Error("telegram: bot does not receive messages", "error", err)
		} else {
			slog.Warn("telegram: get updates", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(time.Duration(failures)*5*time.Second, maxPause)):
		}
	}
}

// poll ждёт сообщения и обрабатывает их. Возвращает offset: сообщение, которое
// обработать не удалось, придёт ещё раз.
func (s *Service) poll(ctx context.Context, offset int64) (int64, error) {
	updates, err := s.bot.updates(ctx, offset)
	if err != nil {
		return offset, err
	}
	for _, u := range updates {
		if err := s.receive(ctx, u); err != nil {
			return offset, err
		}
		offset = u.ID + 1
	}
	return offset, nil
}

// receive отвечает на личное сообщение. В группах бот молчит.
func (s *Service) receive(ctx context.Context, u update) error {
	if u.Message == nil || u.Message.Chat.Type != "private" {
		return nil
	}
	if u.Message.Contact != nil && s.codes != nil {
		return s.acceptContact(ctx, u.Message.Chat.ID, u.Message.From.ID, *u.Message.Contact)
	}
	answer, buttons := help, markup(nil)
	// Недействующей ссылке из админки отвечает help, остальным - просьба о номере.
	if s.codes != nil && (u.Message.Text == "/start "+loginStart || !strings.HasPrefix(u.Message.Text, "/start ")) {
		answer, buttons = sharePhone, phoneButton()
	}
	if token, ok := strings.CutPrefix(u.Message.Text, "/start "); ok {
		from := u.Message.From
		connected, err := s.accept(ctx, strings.TrimSpace(token), u.Message.Chat.ID, displayName(from.FirstName, from.LastName, from.Username))
		if err != nil {
			return err
		}
		if connected != "" {
			answer = connected
		}
	}
	s.answer(ctx, u.Message.Chat.ID, answer, buttons)
	return nil
}

// answer отвечает в чат. Сбой не мешает принимать следующие сообщения: всё
// важное к этому моменту записано.
func (s *Service) answer(ctx context.Context, chatID int64, text string, buttons markup) {
	if err := s.bot.send(ctx, chatID, text, buttons); err != nil {
		slog.Warn("telegram: answer", "error", err)
	}
}

// accept гасит токен и подключает чат. Возвращает ответ бота или пустую строку,
// если токен не действует.
func (s *Service) accept(ctx context.Context, token string, chatID int64, name string) (answer string, err error) {
	hash := sha256.Sum256([]byte(token))
	storeID, err := s.db.FindTelegramToken(ctx, hash)
	if err == nil {
		err = s.inStore(ctx, storeID, func(q *queries.Queries) error {
			used, err := q.UseTelegramToken(ctx, hash[:])
			if err != nil {
				return err
			}
			if err := q.SaveTelegramLink(ctx, queries.SaveTelegramLinkParams{UserID: used.UserID, ChatID: chatID, Name: name, Lang: used.Lang}); err != nil {
				return fmt.Errorf("save telegram link: %w", err)
			}
			storeName, err := q.GetStoreName(ctx)
			if err != nil {
				return fmt.Errorf("get store name: %w", err)
			}
			answer = fmt.Sprintf(texts[used.Lang].connected, storeName)
			// Имя и номер чата в аудит-лог не попадают.
			return audit.Record(ctx, q, audit.Entry{UserID: used.UserID, Action: audit.TelegramConnect})
		})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("connect telegram: %w", err)
	}
	return answer, nil
}

// displayName - имя сотрудника в Telegram: "Фирдавс С. (@firdavs)".
func displayName(first, last, username string) string {
	name := strings.TrimSpace(first + " " + last)
	if username != "" {
		name = strings.TrimSpace(name + " (@" + username + ")")
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > maxName {
		name = string(runes[:maxName])
	}
	return name
}
