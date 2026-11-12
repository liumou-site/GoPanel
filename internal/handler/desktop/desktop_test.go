package desktop

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	desktopsvc "cnb.cool/liumou178/GoPanel/internal/service/desktop"
)

func TestWsErrorStatus(t *testing.T) {
	for _, err := range []error{desktopsvc.ErrTicketInvalid, desktopsvc.ErrTicketExpired} {
		if got := wsErrorStatus(err); got != http.StatusForbidden {
			t.Errorf("wsErrorStatus(%v) = %d，期望 403", err, got)
		}
		if got := wsErrorStatus(fmt.Errorf("ctx: %w", err)); got != http.StatusForbidden {
			t.Errorf("包装的票据错误应仍判 403，实际 %d", got)
		}
	}
	for _, err := range []error{nil, errors.New("other")} {
		if got := wsErrorStatus(err); got != http.StatusBadRequest {
			t.Errorf("wsErrorStatus(%v) = %d，期望 400", err, got)
		}
	}
}
