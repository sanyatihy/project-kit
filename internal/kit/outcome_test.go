package kit

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorCodeSurvivesWrappingAndDefaultsToOther(t *testing.T) {
	t.Parallel()
	lost := coded(CodeClaimed, &NotYours{"taken", "choose other work"})
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errors.New("plain"), CodeOther},
		{lost, CodeClaimed},
		{fmt.Errorf("context: %w", coded(CodeRemoteUnreachable, errors.New("x"))), CodeRemoteUnreachable},
		{&publicationError{PublicationConfirmed, "c", fmt.Errorf("audit: %w", coded(CodeRemoteUnreachable, errors.New("x")))}, CodeRemoteUnreachable},
	} {
		if got := ErrorCode(tc.err); got != tc.want {
			t.Errorf("ErrorCode(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
	var taken *NotYours
	if !errors.As(lost, &taken) || lost.Error() != "taken" {
		t.Error("a coded NotYours must still read as NotYours, with its own message")
	}
	if coded(CodeOther, nil) != nil {
		t.Error("coding no error must stay no error")
	}
}
