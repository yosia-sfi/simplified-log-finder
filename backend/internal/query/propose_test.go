package query

import (
	"testing"
	"time"
)

func TestProposeWindowIsTheTimeWithinTheApproximateWidth(t *testing.T) {
	fs := FilterSet{Time: TimeSpec{Kind: "vague", At: "2026-11-20T15:00:00+07:00"}}
	prop, ok := ProposeWindow(fs, DefaultParams())
	if !ok {
		t.Fatal("expected a proposal for a full date-time")
	}
	wantFrom := time.Date(2026, 11, 20, 7, 30, 0, 0, time.UTC) // 14:30 WIB
	wantTo := time.Date(2026, 11, 20, 8, 30, 0, 0, time.UTC)   // 15:30 WIB
	if !prop.Window.From.Equal(wantFrom) || !prop.Window.To.Equal(wantTo) {
		t.Errorf("window = %v to %v, want %v to %v", prop.Window.From, prop.Window.To, wantFrom, wantTo)
	}
	if prop.AssumedDate {
		t.Error("a full date-time never has an assumed date")
	}
}

func TestProposeWindowNeedsAFullDateTime(t *testing.T) {
	for _, at := range []string{"", "15:00", "tadi sore", "2026-11-20"} {
		if _, ok := ProposeWindow(FilterSet{Time: TimeSpec{Kind: "vague", At: at}}, DefaultParams()); ok {
			t.Errorf("at=%q: a proposal was made without a full date-time", at)
		}
	}
}

func TestResolveVagueWithoutADateTimeNeedsAWindow(t *testing.T) {
	_, _, err := Resolve(FilterSet{Time: TimeSpec{Kind: "vague"}}, false, time.Now(), DefaultParams())
	if err != ErrWindowRequired {
		t.Errorf("err = %v, want ErrWindowRequired", err)
	}
}
