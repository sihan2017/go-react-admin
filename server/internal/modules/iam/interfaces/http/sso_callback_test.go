package http

import (
	"errors"
	"testing"
)

func TestSSOBrowserCallbackLocation(t *testing.T) {
	if got := ssoBrowserCallbackLocation(nil); got != "/admin/auth/sso-callback" {
		t.Fatalf("successful SSO callback = %q", got)
	}
	if got := ssoBrowserCallbackLocation(errors.New("bad state")); got != "/admin/auth/sso-callback?error=bad+state" {
		t.Fatalf("failed SSO callback = %q", got)
	}
}
