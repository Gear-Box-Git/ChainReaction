package ui

import (
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestInternetScreenExplainsBadCodes(t *testing.T) {
	a := newTestApp()
	for range 3 {
		a.run(key(ebiten.KeyArrowDown))
	}
	a.run(key(ebiten.KeyEnter))
	s, ok := a.screen.(*internetScreen)
	if !ok {
		t.Fatalf("on %T", a.screen)
	}
	s.form.focusOn(s.invite)
	a.run(key(ebiten.KeyEnter))
	if !strings.Contains(s.fail, "Enter the invite code") {
		t.Errorf("without a code: %q", s.fail)
	}
	a.run(typed("192.168.1.20"))
	a.run(key(ebiten.KeyEnter))
	if a.screen != screen(s) || !strings.Contains(s.fail, "not an invite code") {
		t.Errorf("with an address: %q on %T", s.fail, a.screen)
	}
	a.run(key(ebiten.KeyEscape))
	if _, ok := a.screen.(*titleScreen); !ok {
		t.Errorf("on %T", a.screen)
	}
}

func TestCodeBoxShowsTheWholeCode(t *testing.T) {
	code := strings.Repeat("W", 3*codeLine+5) // the widest letter
	b := newCodeBox(code, 0)
	if got := strings.Join(b.lines(), ""); got != code {
		t.Fatalf("shows %q", got)
	}
}
