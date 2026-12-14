// Command platform-key создаёт ключ приложения-аутентификатора для супер-админа.
// Ключ нигде не сохраняется: его нужно внести в приложение и в настройки сервера.
package main

import (
	"fmt"
	"os"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/totp"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "Использование: npm run platform:key -- 900000001")
		os.Exit(2)
	}
	number, err := phone.Normalize(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "Неверный номер:", err)
		os.Exit(2)
	}
	key := totp.NewKey().Encode()
	fmt.Printf(`1. Добавьте ключ в приложение-аутентификатор (тип: по времени):
   %s
   или откройте на телефоне ссылку:
   otpauth://totp/Online%%20Market:%%2B%s?secret=%s&issuer=Online%%20Market
2. Добавьте в настройки сервера (.env), несколько записей через запятую:
   PLATFORM_ADMINS=%s:%s
3. Перезапустите API. Ключ равносилен паролю: не пересылайте и не коммитьте его.
`, key, number[1:], key, number, key)
}
