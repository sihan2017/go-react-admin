package application

import (
	"reflect"
	"testing"
)

func TestApplicationsFor(t *testing.T) {
	if got, want := applicationsFor([]string{"app:dsh:access"}), []Application{{ID: "dsh", Href: "/"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("DSH-only applications = %#v, want %#v", got, want)
	}
	if got, want := applicationsFor([]string{"app:admin:access", "app:dsh:access"}), []Application{{ID: "admin", Href: "/admin/"}, {ID: "dsh", Href: "/"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("combined applications = %#v, want %#v", got, want)
	}
}
