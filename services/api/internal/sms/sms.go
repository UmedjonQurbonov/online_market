// Package sms отправляет SMS через сменного провайдера.
package sms

import (
	"context"
	"fmt"
	"io"
)

// Provider отправляет одно сообщение. Номер передаётся в формате E.164.
type Provider interface {
	Send(ctx context.Context, phone, text string) error
}

// Fake вместо отправки печатает сообщение. Только для разработки: в production
// сервер с ним не запускается, см. config.Load.
type Fake struct{ Out io.Writer }

// Send печатает сообщение вместе с кодом.
func (f Fake) Send(_ context.Context, phone, text string) error {
	_, err := fmt.Fprintf(f.Out, "\n[fake SMS] %s: %s\n\n", phone, text)
	return err
}
