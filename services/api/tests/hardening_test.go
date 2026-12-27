package tests

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"strings"
	"testing"
	"time"
)

// signed assina a nota de nfceXML como a loja faria.
func signed(t *testing.T, note string) string {
	t.Helper()
	tpl := &x509.Certificate{SerialNumber: big.NewInt(7), Subject: pkix.Name{CommonName: "MERCADO FICTICIO:11222333000181"},
		NotBefore: time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC), NotAfter: time.Now().Add(time.Hour)}
	leaf, err := x509.CreateCertificate(rand.Reader, tpl, testCA(), &testKey().PublicKey, testKey())
	if err != nil {
		t.Fatal(err)
	}
	const dsig, c14n = "http://www.w3.org/2000/09/xmldsig#", "http://www.w3.org/TR/2001/REC-xml-c14n-20010315"
	i, j, k := strings.Index(note, "<infNFe"), strings.Index(note, "<Signature"), strings.Index(note, "</NFe>")
	id := note[strings.Index(note, `Id="`)+4:]
	id = id[:strings.Index(id, `"`)]
	content := strings.Replace(note[i:j], `versao="4.00" Id="`+id+`"`, `Id="`+id+`" versao="4.00"`, 1) // ordem canônica
	digest := sha1.Sum([]byte(strings.Replace(content, "<infNFe", `<infNFe xmlns="http://www.portalfiscal.inf.br/nfe"`, 1)))
	b64 := base64.StdEncoding.EncodeToString
	info := `<CanonicalizationMethod Algorithm="` + c14n + `"></CanonicalizationMethod><SignatureMethod Algorithm="` + dsig + `rsa-sha1"></SignatureMethod><Reference URI="#` + id +
		`"><Transforms><Transform Algorithm="` + dsig + `enveloped-signature"></Transform><Transform Algorithm="` + c14n + `"></Transform></Transforms><DigestMethod Algorithm="` + dsig +
		`sha1"></DigestMethod><DigestValue>` + b64(digest[:]) + `</DigestValue></Reference></SignedInfo>`
	sum := sha1.Sum([]byte(`<SignedInfo xmlns="` + dsig + `">` + info))
	value, err := rsa.SignPKCS1v15(rand.Reader, testKey(), crypto.SHA1, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return note[:j] + `<Signature xmlns="` + dsig + `"><SignedInfo>` + info + `<SignatureValue>` + b64(value) + `</SignatureValue><KeyInfo><X509Data><X509Certificate>` +
		b64(leaf) + `</X509Certificate></X509Data></KeyInfo></Signature>` + strings.Replace(note[k:], "<digVal>abc=", "<digVal>"+b64(digest[:]), 1)
}

func TestSignedFileReplacesUnsigned(t *testing.T) {
	e := setup(t)
	e.enableLookup()
	c := e.register()
	ws, k := c.workspace(), key("13", 7, "1")
	forged := strings.Replace(nfceXML(k, 7, true), "Arroz", "Notebook", 1)
	id := doc(c.upload(ws, forged).result(0))["id"]
	if d := c.document(ws, id).body; d["signatureVerified"] != false || d["fiscalStatus"] != "authorized" {
		t.Fatalf("%v", d)
	}
	if r := c.upload(ws, signed(t, nfceXML(k, 7, false))).result(0); r["outcome"] != "completed" {
		t.Fatalf("%v", r)
	}
	// O protocolo do arquivo substituído não vale para o novo.
	d := c.document(ws, id).body
	if d["signatureVerified"] != true || d["items"].([]any)[0].(m)["description"] != "Arroz" || d["fiscalStatus"] != "unknown" {
		t.Errorf("%v", d)
	}
	if r := c.upload(ws, forged).result(0); r["outcome"] != "duplicate" {
		t.Errorf("%v", r)
	}

	// Sem assinatura conferida, a SEFAZ prevalece mesmo sem divergência de valor.
	k = key("13", 8, "1")
	id = doc(c.upload(ws, strings.NewReplacer("12-24T", "12-17T", "<vNF>3.33", "<vNF>1221.78").Replace(nfceXML(k, 8, false))).result(0))["id"]
	e.pages.answer(sefazPage(t, k, 8), nil)
	c.capture(ws, "qr_code", qrBase+k+"|3|1")
	e.lookups(9)
	if d := c.document(ws, id).body; d["dataSource"] != "sefaz" || d["fiscalStatusSource"] != "sefaz_page" || d["signatureVerified"] != false {
		t.Errorf("%v", d)
	}
	// Com ela, o arquivo fica e a autorização vista na página é registrada.
	k = key("13", 9, "1")
	id = doc(c.upload(ws, signed(t, strings.NewReplacer("12-24T", "12-17T", "<vNF>3.33", "<vNF>1221.78").Replace(nfceXML(k, 9, false)))).result(0))["id"]
	e.pages.answer(sefazPage(t, k, 9), nil)
	c.capture(ws, "qr_code", qrBase+k+"|3|1")
	e.lookups(9)
	if d := c.document(ws, id).body; d["dataSource"] != "xml" || d["fiscalStatus"] != "authorized" || d["fiscalStatusSource"] != "sefaz_page" {
		t.Errorf("%v", d)
	}
}

func TestBadItemDoesNotStopBatch(t *testing.T) {
	e := setup(t)
	e.enableLookup()
	c := e.register()
	ws := c.workspace()
	good := func(n int) string { return nfceXML(key("13", n, "1"), n, false) }
	item := good(2)[strings.Index(good(2), "<det"):strings.Index(good(2), "<total>")]
	r := c.expect(200, "", c.upload(ws, good(1), strings.Replace(good(2), item, item+item, 1), good(3)))
	if errCode(r.result(1)) != "INVALID_XML" || r.result(2)["outcome"] != "created" {
		t.Errorf("%v", r.body)
	}
	hash := strings.Repeat("A1", 20)
	for _, bad := range []string{"%00", "%ff", "%0A"} {
		c.expect(422, "INVALID_QR_CODE", c.capture(ws, "qr_code", qrBase+key("13", 9, "1")+"|2|1|1|"+hash+bad))
	}
}

// Um clique no e-mail não pode entregar o endereço a quem o cadastrou antes.
func TestConfirmingEmailNeedsTheAccount(t *testing.T) {
	e := setup(t)
	squatter := e.register()
	e.runJobs()
	token := squatter.mailedToken("confirmar-email")
	owner, other := e.client(), e.register()
	confirm := func(c *client, pass string) response {
		return c.do("POST", "/auth/email-verification/confirm", m{"token": token, "password": pass})
	}
	owner.expect(422, "PASSWORD_REQUIRED", confirm(owner, ""))
	other.expect(422, "PASSWORD_REQUIRED", confirm(other, ""))
	fieldError(t, confirm(owner, "errada-errada"), "password")
	if squatter.do("GET", "/auth/me", nil).body["emailVerified"] != false {
		t.Fatal("confirmou sem a senha")
	}
	// A dona do e-mail assume a conta redefinindo a senha.
	owner.expect(202, "", owner.do("POST", "/auth/password-reset", m{"email": squatter.email}))
	e.runJobs()
	owner.expect(204, "", owner.do("POST", "/auth/password-reset/confirm", m{"token": squatter.mailedToken("redefinir-senha"), "password": "senha-da-dona-1"}))
	squatter.expect(401, "UNAUTHENTICATED", squatter.do("GET", "/auth/me", nil))

	c := e.register()
	e.runJobs()
	token = c.mailedToken("confirmar-email")
	owner.expect(204, "", confirm(owner, password))
}

func TestResetFreesBlockedAccountAndWarns(t *testing.T) {
	e := setup(t)
	c := e.verified()
	block := func() {
		t.Helper()
		if err := e.cache.Set(context.Background(), "rl:login-account:"+c.email, 1000, time.Minute).Err(); err != nil {
			t.Fatal(err)
		}
	}
	block()
	login := func(from *client, pass string) response {
		return from.do("POST", "/auth/login", m{"email": c.email, "password": pass})
	}
	home := e.client()
	home.ip = c.ip
	home.expect(200, "", login(home, password)) // só se cadastrou daqui
	away := e.client()
	r := away.expect(429, "RATE_LIMITED", login(away, password))
	if !strings.Contains(r.body["error"].(m)["message"].(string), "redefina a senha") {
		t.Errorf("%v", r.body)
	}
	away.expect(202, "", away.do("POST", "/auth/password-reset", m{"email": c.email}))
	e.runJobs()
	away.expect(204, "", away.do("POST", "/auth/password-reset/confirm", m{"token": c.mailedToken("redefinir-senha"), "password": "nova-senha-forte"}))
	away.expect(200, "", login(away, "nova-senha-forte"))
	e.runJobs()
	if msgs := e.mail.sent[c.email]; !strings.Contains(msgs[len(msgs)-1], "senha da sua conta foi alterada") {
		t.Errorf("sem aviso: %q", msgs)
	}
}

func TestMembersJoinByInvite(t *testing.T) {
	e := setupEmpty(t) // configuração de fábrica
	dev := e.develop()
	owner, guest := e.verified(), e.verified()
	ws := "/workspaces/" + owner.workspace()
	body := m{"email": guest.email, "role": "admin"}
	owner.expect(403, "INVITE_REQUIRED", owner.do("POST", ws+"/members", body))
	// A resposta é a mesma para quem não tem conta.
	owner.expect(403, "INVITE_REQUIRED", owner.do("POST", ws+"/members", m{"email": newEmail(), "role": "admin"}))
	owner.expect(201, "", owner.do("POST", ws+"/invites", body))
	guest.expect(404, "NOT_FOUND", guest.do("GET", ws, nil))
	e.runJobs()
	guest.expect(204, "", guest.do("POST", "/invites/accept", m{"token": guest.mailedToken("convite")}))
	guest.expect(200, "", guest.do("GET", ws, nil))
	owner.expect(409, "ALREADY_MEMBER", owner.do("POST", ws+"/invites", body))
	dev.expect(201, "", dev.do("POST", ws+"/members", m{"email": e.verified().email, "role": "viewer"}))
}

func TestLimitsComeFromSettings(t *testing.T) {
	e := setup(t)
	e.exec(`UPDATE system_settings SET value = '30' WHERE key = 'limits.searches_minute'`)
	c := e.register()
	ws := c.workspace()
	for range 30 {
		c.expect(200, "", c.in(ws, "GET", "/nfce/documents?q=arroz", nil))
	}
	c.expect(429, "RATE_LIMITED", c.in(ws, "GET", "/nfce/documents", nil))
}

func TestRemovedMemberLosesShareLinks(t *testing.T) {
	e := setup(t)
	owner, admin := e.verified(), e.verified()
	ws := owner.workspace()
	member := owner.expect(201, "", owner.do("POST", "/workspaces/"+ws+"/members", m{"email": admin.email, "role": "owner"})).str("id")
	owner.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	owner.expect(200, "", owner.closePeriod(ws, owner.periodPath(ws)))
	pkg := owner.expect(200, "", owner.in(ws, "GET", "/accounting/packages", nil)).items()[0].(m)["id"].(string)
	for _, c := range []*client{owner, admin} {
		c.expect(201, "", c.in(ws, "POST", "/accounting/packages/"+pkg+"/shares", m{"recipientEmail": accountantEmail}))
	}
	owner.expect(204, "", owner.do("DELETE", "/workspaces/"+ws+"/members/"+member, nil))
	if list := owner.shares(ws); list[0].(m)["status"] != "revoked" || list[1].(m)["status"] != "active" {
		t.Errorf("%v", list)
	}
}

func TestHeadersAndMethods(t *testing.T) {
	e := setup(t)
	c := e.register()
	r := c.expect(405, "METHOD_NOT_ALLOWED", c.do("PUT", "/auth/login", nil))
	if r.header.Get("Allow") != "POST" || r.header.Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" || r.header.Get("Cache-Control") != "no-store" {
		t.Errorf("%v", r.header)
	}
	c.expect(404, "NOT_FOUND", c.do("GET", "/nada", nil))
}
