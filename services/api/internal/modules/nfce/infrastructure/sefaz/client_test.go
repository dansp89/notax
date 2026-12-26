package sefaz

import (
	"context"
	"testing"
)

func TestOnlyPublicAddresses(t *testing.T) {
	for _, a := range []string{"127.0.0.1:443", "10.0.0.5:443", "172.18.0.2:443", "192.168.1.1:443", "169.254.169.254:443", "100.64.0.1:443",
		"0.0.0.0:443", "[::1]:443", "[fd00::1]:443", "[fe80::1]:443", "[::ffff:10.0.0.1]:443", "200.10.20.30:80"} {
		if publicOnly("tcp", a, nil) == nil {
			t.Errorf("%s deveria ser recusado", a)
		}
	}
	if err := publicOnly("tcp", "200.10.20.30:443", nil); err != nil {
		t.Error(err)
	}
}

func TestOnlyAllowedHosts(t *testing.T) {
	c := NewClient("sefaz.example")
	for _, u := range []string{"http://sefaz.example/", "https://outro.example/", "https://sefaz.example:8443/", "https://a@sefaz.example/", "https://sefaz.example.mal.test/"} {
		if _, err := c.Fetch(context.Background(), u); err == nil || err.Error() != "endereço de consulta não permitido" {
			t.Errorf("%s: %v", u, err)
		}
	}
}
