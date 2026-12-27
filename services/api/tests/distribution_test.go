package tests

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"notax/api/internal/app"
	"notax/api/internal/modules/nfe/certificate"
	"notax/api/internal/modules/nfe/sefaz"
)

type fakeSEFAZ struct {
	mu      sync.Mutex
	nsus    []int64
	batches []string
	err     error
	acked   []string
	refuse  bool
}

func (f *fakeSEFAZ) Distribute(_ context.Context, _ certificate.Certificate, _ string, nsu int64) (sefaz.Batch, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nsus = append(f.nsus, nsu)
	if f.err != nil {
		return sefaz.Batch{}, f.err
	}
	if len(f.batches) == 0 {
		return sefaz.ParseBatch([]byte(batchXML("137", nsu, nsu)))
	}
	b := f.batches[0]
	f.batches = f.batches[1:]
	return sefaz.ParseBatch([]byte(b))
}

func (f *fakeSEFAZ) Acknowledge(_ context.Context, _ certificate.Certificate, keys []string) (map[string]sefaz.EventResult, error) {
	f.acked = append(f.acked, keys...)
	out := map[string]sefaz.EventResult{}
	for _, k := range keys {
		out[k] = sefaz.EventResult{OK: !f.refuse, Reason: "596 Rejeicao: fora do prazo"}
	}
	return out, nil
}

func batchXML(status string, last, highest int64, docs ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope"><e:Body><r><retDistDFeInt xmlns="http://www.portalfiscal.inf.br/nfe"><tpAmb>1</tpAmb><cStat>%s</cStat><xMotivo>Motivo</xMotivo><ultNSU>%015d</ultNSU><maxNSU>%015d</maxNSU><loteDistDFeInt>`, status, last, highest)
	for _, d := range docs {
		schema, content, _ := strings.Cut(d, "|")
		var z bytes.Buffer
		w := gzip.NewWriter(&z)
		w.Write([]byte(content))
		w.Close()
		fmt.Fprintf(&b, `<docZip NSU="1" schema="%s">%s</docZip>`, schema, base64.StdEncoding.EncodeToString(z.Bytes()))
	}
	return b.String() + `</loteDistDFeInt></retDistDFeInt></r></e:Body></e:Envelope>`
}

const company = "99888777000166"

func nfeKey(number int) string {
	k := key("13", number, "1")
	return withDigit(k[:20] + "55" + k[22:43])
}

func withDigit(k string) string {
	sum, weight := 0, 2
	for i := len(k) - 1; i >= 0; i-- {
		sum += int(k[i]-'0') * weight
		if weight++; weight > 9 {
			weight = 2
		}
	}
	if r := sum % 11; r > 1 {
		return k + string(rune('0'+11-r))
	}
	return k + "0"
}

func procNFe(k string, number int, recipient string) string {
	x := strings.Replace(nfceXML(k, number, true), "<mod>65", "<mod>55", 1)
	return "procNFe_v4.00.xsd|" + strings.Replace(x, "</emit>", "</emit><dest><CNPJ>"+recipient+"</CNPJ><xNome>Empresa Ficticia</xNome></dest>", 1)
}

func resNFe(k string) string {
	return `resNFe_v1.01.xsd|<resNFe xmlns="http://www.portalfiscal.inf.br/nfe" versao="1.01"><chNFe>` + k +
		`</chNFe><CNPJ>11222333000181</CNPJ><xNome>Fornecedor Ficticio</xNome><dhEmi>2026-12-24T23:30:00-04:00</dhEmi><vNF>3.33</vNF><cSitNFe>1</cSitNFe></resNFe>`
}

func cancellation(k string) string {
	return `resEvento_v1.01.xsd|<resEvento xmlns="http://www.portalfiscal.inf.br/nfe"><chNFe>` + k + `</chNFe><tpEvento>110111</tpEvento></resEvento>`
}

var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// pfx gera um certificado fictício, com o CNPJ no campo da ICP-Brasil.
func pfx(t *testing.T, cnpj string, until time.Time) []byte {
	t.Helper()
	value, _ := asn1.Marshal([]byte(cnpj))
	oid, _ := asn1.Marshal(asn1.ObjectIdentifier{2, 16, 76, 1, 3, 3})
	explicit, _ := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: value})
	san, _ := asn1.Marshal([]asn1.RawValue{{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: append(oid, explicit...)}})
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "EMPRESA FICTICIA LTDA:" + cnpj},
		NotBefore: time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC), NotAfter: until,
		ExtraExtensions: []pkix.Extension{{Id: asn1.ObjectIdentifier{2, 5, 29, 17}, Value: san}}}
	return sign(t, tpl, testCA())
}

// testCA faz o papel da ICP-Brasil.
var testCA = sync.OnceValue(func() *x509.Certificate {
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "AC FICTICIA"}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), NotAfter: time.Now().Add(72 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &testKey().PublicKey, testKey())
	if err != nil {
		panic(err)
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		panic(err)
	}
	return ca
})

func testRoots() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(testCA())
	return p
}

func sign(t *testing.T, tpl, issuer *x509.Certificate) []byte {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, tpl, issuer, &testKey().PublicKey, testKey())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pkcs12.Modern.Encode(testKey(), leaf, nil, "segredo-do-pfx")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (c *client) certificate(ws string, file []byte, password string) response {
	c.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	w, _ := form.CreateFormFile("file", "empresa.pfx")
	w.Write(file)
	form.WriteField("password", password)
	form.Close()
	r := httptest.NewRequest("PUT", app.Prefix+"/nfe/certificate", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+c.token)
	r.Header.Set("X-Workspace-Id", ws)
	rec := httptest.NewRecorder()
	c.app.Handler.ServeHTTP(rec, r)
	res := response{status: rec.Code, header: rec.Header()}
	if err := json.Unmarshal(rec.Body.Bytes(), &res.body); err != nil {
		c.Fatalf("%s", rec.Body)
	}
	return res
}

func (e *env) distribute() bool {
	e.Helper()
	worked, err := e.app.Distribution.RunOne(context.Background())
	if err != nil {
		e.Fatal(err)
	}
	return worked
}

// search libera a espera e executa uma busca pedida pela pessoa.
func (c *client) search(ws string) m {
	c.Helper()
	c.exec(`UPDATE nfe_distributions SET allowed_at = NULL`)
	c.expect(200, "", c.do("POST", "/nfe/distribution/run", nil, "X-Workspace-Id", ws))
	if !c.distribute() {
		c.Fatal("nada foi executado")
	}
	return c.expect(200, "", c.do("GET", "/nfe/distribution", nil, "X-Workspace-Id", ws)).body
}

func TestCertificate(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	valid := pfx(t, company, time.Now().Add(24*time.Hour))
	fields := func(r response) m { return c.expect(400, "VALIDATION_FAILED", r).body["error"].(m)["fields"].(m) }
	if fields(c.certificate(ws, valid, "errada"))["password"] == nil || fields(c.certificate(ws, []byte("x"), ""))["file"] == nil ||
		fields(c.certificate(ws, pfx(t, company, time.Now().Add(-time.Hour)), "segredo-do-pfx"))["file"] == nil ||
		fields(c.certificate(ws, pfx(t, "12345678901", time.Now().Add(time.Hour)), "segredo-do-pfx"))["file"] == nil {
		t.Error("aceitou certificado inválido")
	}
	// Feito em casa, com o CNPJ de outra empresa: não reserva o CNPJ dela.
	fake := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "EMPRESA FICTICIA LTDA:" + company}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	if fields(c.certificate(ws, sign(t, fake, fake), "segredo-do-pfx"))["file"] == nil || e.count(`SELECT count(*) FROM nfe_certificates`) != 0 {
		t.Error("aceitou certificado autoassinado")
	}
	on := m{"enabled": true, "intervalHours": 6, "acknowledge": false}
	c.expect(422, "CERTIFICATE_REQUIRED", c.do("PUT", "/nfe/distribution", on, "X-Workspace-Id", ws))
	c.expect(422, "CERTIFICATE_REQUIRED", c.do("POST", "/nfe/distribution/run", nil, "X-Workspace-Id", ws))

	r := c.expect(200, "", c.certificate(ws, valid, "segredo-do-pfx")).body
	if cert := r["certificate"].(m); cert["cnpj"] != company || cert["holder"] != "EMPRESA FICTICIA LTDA" || r["enabled"] != false || r["acknowledge"] != false {
		t.Errorf("%v", r)
	}
	der := x509.MarshalPKCS1PrivateKey(testKey())
	if e.count(`SELECT count(*) FROM nfe_certificates WHERE position($1::bytea in sealed) > 0`, der[100:150]) != 0 ||
		e.count(`SELECT count(*) FROM audit_logs WHERE metadata::text LIKE '%segredo%'`) != 0 {
		t.Error("segredo gravado em claro")
	}

	// Outro workspace não pode usar o mesmo CNPJ, nem ver a configuração deste.
	other := e.register()
	other.expect(409, "CNPJ_IN_USE", other.certificate(other.workspace(), valid, "segredo-do-pfx"))
	if r := other.do("GET", "/nfe/distribution", nil, "X-Workspace-Id", ws); r.status == 200 {
		t.Errorf("vazou: %v", r.body)
	}

	c.expect(400, "VALIDATION_FAILED", c.do("PUT", "/nfe/distribution", m{"enabled": true, "intervalHours": 2, "acknowledge": false}, "X-Workspace-Id", ws))
	c.expect(200, "", c.do("PUT", "/nfe/distribution", on, "X-Workspace-Id", ws))
	e.exec(`UPDATE system_settings SET value = 'false' WHERE key = 'nfe.distribution'`)
	if e.distribute() || len(e.sefaz.nsus) != 0 {
		t.Error("buscou com a instalação desligada")
	}
	e.exec(`UPDATE system_settings SET value = 'true' WHERE key = 'nfe.distribution'`)
	if r := c.expect(200, "", c.do("DELETE", "/nfe/certificate", nil, "X-Workspace-Id", ws)).body; r["certificate"] != nil || r["enabled"] != false || e.distribute() {
		t.Errorf("%v", r)
	}
	other.expect(200, "", other.certificate(other.workspace(), valid, "segredo-do-pfx"))
}

func TestDistribution(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.expect(200, "", c.certificate(ws, pfx(t, company, time.Now().Add(24*time.Hour)), "segredo-do-pfx"))
	c.expect(200, "", c.do("PUT", "/nfe/distribution", m{"enabled": true, "intervalHours": 3, "acknowledge": false}, "X-Workspace-Id", ws))

	full, summary, foreign := nfeKey(1), nfeKey(2), nfeKey(3)
	e.sefaz.batches = []string{
		batchXML("138", 50, 60, procNFe(full, 1, company), procNFe(foreign, 3, "11222333000181"), "procNFe_v4.00.xsd|<lixo"),
		batchXML("138", 60, 60, resNFe(summary), "resCTe_v1.xsd|<x/>"),
	}
	if !e.distribute() || e.distribute() {
		t.Fatal("deveria executar exatamente uma busca")
	}
	state := func() m { return c.expect(200, "", c.do("GET", "/nfe/distribution", nil, "X-Workspace-Id", ws)).body }
	s := state()
	if fmt.Sprint(e.sefaz.nsus) != "[0 50]" || s["lastStatus"] != "ok" || s["lastImported"] != 1.0 || s["pendingCount"] != 1.0 || s["allowedAt"] == nil ||
		s["lastMessage"] != "Documentos recebidos da SEFAZ: 5 (notas completas: 1; resumos de notas: 1; notas de outros compradores: 1; avisos sem nota: 1; documentos ilegíveis: 1)." || len(e.sefaz.acked) != 0 {
		t.Errorf("%v %v", e.sefaz.nsus, s)
	}
	if n := e.count(`SELECT count(*) FROM nfe_distributions WHERE next_run_at BETWEEN now() + interval '170 minutes' AND now() + interval '181 minutes' AND last_nsu = 60`); n != 1 {
		t.Error("agendamento errado")
	}
	c.expect(409, "TOO_EARLY", c.do("POST", "/nfe/distribution/run", nil, "X-Workspace-Id", ws))

	// A NF-e aparece como as outras notas e tem o arquivo original.
	items := c.expect(200, "", c.do("GET", "/nfce/documents", nil, "X-Workspace-Id", ws)).body["items"].([]any)
	if len(items) != 1 || items[0].(m)["model"] != "55" || items[0].(m)["accessKey"] != full || e.storedFiles() != 1 {
		t.Fatalf("%v", items)
	}
	id := items[0].(m)["id"]
	if d := c.document(ws, id).body; d["fiscalStatus"] != "authorized" || d["lookupUrl"] != nil || len(d["parties"].([]any)) != 2 {
		t.Errorf("%v", d)
	}

	// Com a autorização da empresa, a ciência é enviada e o XML substitui o resumo.
	c.expect(200, "", c.do("PUT", "/nfe/distribution", m{"enabled": true, "intervalHours": 3, "acknowledge": true}, "X-Workspace-Id", ws))
	c.search(ws)
	if len(e.sefaz.acked) != 1 || e.sefaz.acked[0] != summary {
		t.Errorf("%v", e.sefaz.acked)
	}
	p := c.expect(200, "", c.do("GET", "/nfe/distribution/pending", nil, "X-Workspace-Id", ws)).body["items"].([]any)
	if len(p) != 1 || p[0].(m)["status"] != "acknowledged" || p[0].(m)["totalAmount"] != "3.33" {
		t.Errorf("%v", p)
	}
	total := func() any {
		return c.expect(200, "", c.do("GET", "/fiscal-periods", nil, "X-Workspace-Id", ws)).body["items"].([]any)[0].(m)["totalAmount"]
	}
	e.sefaz.batches = []string{batchXML("138", 70, 70, procNFe(summary, 2, company))}
	if s := c.search(ws); s["pendingCount"] != 0.0 || s["lastImported"] != 1.0 || len(e.sefaz.acked) != 1 || total() != "6.66" {
		t.Errorf("%v %v", s, total())
	}
	// Uma nota cancelada continua na lista, fora dos totais.
	e.sefaz.batches = []string{batchXML("138", 71, 71, cancellation(full))}
	c.search(ws)
	if d := c.document(ws, id).body; d["fiscalStatus"] != "cancelled" || d["fiscalStatusSource"] != "sefaz_event" || total() != "3.33" {
		t.Errorf("%v %v", d["fiscalStatus"], total())
	}
	// Lote repetido não duplica nada; cancelamento anterior ao XML também vale.
	late := nfeKey(4)
	e.sefaz.batches = []string{batchXML("138", 74, 74, procNFe(summary, 2, company), resNFe(late), cancellation(late), procNFe(late, 4, company))}
	if s := c.search(ws); s["lastImported"] != 1.0 || e.count(`SELECT count(*) FROM fiscal_documents WHERE fiscal_status = 'cancelled'`) != 2 || total() != "3.33" {
		t.Errorf("%v", s)
	}
}

func TestDistributionFailures(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	c.expect(200, "", c.certificate(ws, pfx(t, company, time.Now().Add(24*time.Hour)), "segredo-do-pfx"))
	// Com a busca desligada, "Buscar agora" roda uma vez e nada fica agendado.
	e.sefaz.err = errors.New("fora do ar")
	if s := c.search(ws); s["lastStatus"] != "unavailable" || s["allowedAt"] != nil || s["nextRunAt"] != nil {
		t.Errorf("%v", s)
	}
	e.sefaz.err = sefaz.StatusError(403)
	if s := c.search(ws); s["lastStatus"] != "rejected" {
		t.Errorf("%v", s)
	}
	e.sefaz.err = nil
	e.sefaz.batches = []string{batchXML("656", 0, 0)}
	if s := c.search(ws); s["lastStatus"] != "blocked" || s["allowedAt"] == nil {
		t.Errorf("%v", s)
	}
	e.sefaz.batches = []string{batchXML("593", 0, 0)}
	if s := c.search(ws); s["lastStatus"] != "rejected" || !strings.Contains(s["lastMessage"].(string), "593") {
		t.Errorf("%v", s)
	}
	// Sem avanço do NSU, não insiste.
	n := len(e.sefaz.nsus)
	e.sefaz.batches = []string{batchXML("138", 0, 90), batchXML("138", 0, 90)}
	if c.search(ws); len(e.sefaz.nsus) != n+1 {
		t.Error("repetiu a mesma consulta")
	}
	// Trecho vazio com documentos adiante: continua do ponto certo, após a espera.
	e.sefaz.batches = []string{batchXML("137", 50, 132)}
	if s := c.search(ws); s["nextRunAt"] == nil || s["allowedAt"] == nil || !strings.Contains(s["lastMessage"].(string), "50 de 132") || e.distribute() {
		t.Errorf("%v", s)
	}
	e.exec(`UPDATE nfe_distributions SET next_run_at = now()`)
	if !e.distribute() || e.sefaz.nsus[len(e.sefaz.nsus)-1] != 50 {
		t.Errorf("%v", e.sefaz.nsus)
	}
	e.exec(`UPDATE nfe_distributions SET last_nsu = 0`)
	// Uma ciência recusada fica visível e não é reenviada.
	c.expect(200, "", c.do("PUT", "/nfe/distribution", m{"enabled": false, "intervalHours": 6, "acknowledge": true}, "X-Workspace-Id", ws))
	e.sefaz.refuse = true
	e.sefaz.batches = []string{batchXML("138", 1, 1, resNFe(nfeKey(9)))}
	c.search(ws)
	c.search(ws)
	p := c.expect(200, "", c.do("GET", "/nfe/distribution/pending", nil, "X-Workspace-Id", ws)).body["items"].([]any)
	if len(e.sefaz.acked) != 1 || len(p) != 1 || p[0].(m)["status"] != "failed" || p[0].(m)["message"] == nil {
		t.Errorf("%v %v", e.sefaz.acked, p)
	}
	// Outra empresa recomeça do zero e desligada.
	r := c.expect(200, "", c.certificate(ws, pfx(t, "11222333000181", time.Now().Add(time.Hour)), "segredo-do-pfx")).body
	if r["acknowledge"] != false || r["pendingCount"] != 0.0 || e.count(`SELECT count(*) FROM nfe_distributions WHERE last_nsu = 0`) != 1 {
		t.Errorf("%v", r)
	}
	e.exec(`UPDATE nfe_certificates SET sealed = '\x00'`)
	if s := c.search(ws); s["lastStatus"] != "unreadable" {
		t.Errorf("%v", s)
	}
}
