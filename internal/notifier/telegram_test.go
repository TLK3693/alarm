package notifier

import "testing"

func TestNew_StubWhenNoToken(t *testing.T) {
	t.Skip("TODO: New(\"\", 0) → Notifier с Enabled()==false, без ошибки")
}

func TestSend_StubReturnsNil(t *testing.T) {
	t.Skip("TODO: заглушка Send(ctx, alert) → nil")
}

func TestFormatMessage(t *testing.T) {
	t.Skip("TODO: город + тип + текст + ссылка; спецсимволы экранируются")
}

func TestFormatMessage_NoAttackType(t *testing.T) {
	t.Skip("TODO: AttackType == \"\" → строка без « · »")
}
