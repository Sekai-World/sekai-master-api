package cachehint

import (
	"context"
	"testing"
	"time"
)

func TestNestedWithHintSharesTheOuterHint(t *testing.T) {
	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	outerCtx, outer := WithHint(context.Background())
	innerCtx, inner := WithHint(outerCtx)
	if inner != outer || innerCtx != outerCtx {
		t.Fatal("nested WithHint created a new hint, want the outer one")
	}

	ValidUntil(innerCtx, at.Add(time.Hour))
	ValidUntil(innerCtx, at)
	if until, ok := outer.Until(); !ok || !until.Equal(at) {
		t.Fatalf("outer hint = %s %v, want the earliest inner report %s", until, ok, at)
	}
}

func TestValidUntilWithoutHintDoesNothing(t *testing.T) {
	ValidUntil(context.Background(), time.Now())
	if _, ok := (*Hint)(nil).Until(); ok {
		t.Fatal("nil hint reported a moment")
	}
}
