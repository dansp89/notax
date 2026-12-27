package icpbrasil

import (
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"
)

// As autoridades embutidas formam cadeias completas entre si.
func TestAuthorities(t *testing.T) {
	at, checked := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), 0
	for rest := icpBrasil; ; checked++ {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			break
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !Trusted(c, nil, nil, at) {
			t.Errorf("autoridade sem cadeia: %v", err)
		}
	}
	if checked < 150 {
		t.Errorf("%d autoridades", checked)
	}
}
