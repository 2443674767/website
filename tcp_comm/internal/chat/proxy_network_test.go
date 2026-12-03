package chat

import (
	"net/http/httptest"
	"testing"
)

func TestForwardedHTTPSOnlyFromConfiguredProxyNetwork(t *testing.T) {
	t.Setenv("TRUSTED_PROXY_CIDR", "172.30.83.0/28")
	request := httptest.NewRequest("POST", "http://site.example/api/accounts/login", nil)
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("Origin", "https://site.example")
	request.RemoteAddr = "172.30.83.3:1024"
	if !sameOrigin(request) {
		t.Fatal("rejected HTTPS origin behind configured proxy")
	}
	request.RemoteAddr = "172.30.84.3:1024"
	if sameOrigin(request) {
		t.Fatal("trusted forwarded scheme from outside the configured network")
	}
}
