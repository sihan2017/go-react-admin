package http

import (
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLoginStateApplications(t *testing.T) {
	permissions := map[string]bool{"app:admin:access": true, "app:dsh:access": true}
	want := []gin.H{{"id": "admin", "href": "/admin/"}, {"id": "dsh", "href": "/"}}
	if got := loginStateApplications(permissions); !reflect.DeepEqual(got, want) {
		t.Fatalf("login-state applications = %#v, want %#v", got, want)
	}
}
