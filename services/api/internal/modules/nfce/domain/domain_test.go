package domain

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"notax/api/internal/core/apperr"
)

// Dados sintéticos. A única chave externa é o exemplo publicado na NT 2025.001.
const publishedKey = "43150108287693000157651010000000971000001251"

func makeKey(uf, cnpj, model, emission string) string {
	k := uf + "2612" + cnpj + model + "001" + "000000123" + emission + "12345678"
	return k + string(checkDigit(k))
}

const cnpj = "11222333000181"

func code(err error) string {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return fmt.Sprint(err)
}

func TestAccessKey(t *testing.T) {
	if _, err := ParseAccessKey(publishedKey); err != nil {
		t.Errorf("exemplo oficial recusado: %v", err)
	}
	valid := makeKey("13", cnpj, "65", "1")
	k, err := ParseAccessKey(" " + valid[:4] + " " + valid[4:] + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if k.UF() != "13" || k.Competence() != "2026-12" || k.IssuerTaxID() != cnpj || k.Series() != 1 || k.Number() != 123 {
		t.Errorf("campos: %s %s %s %d %d", k.UF(), k.Competence(), k.IssuerTaxID(), k.Series(), k.Number())
	}
	alpha := makeKey("13", "12ABC34501DE35", "65", "1")
	if _, err := ParseAccessKey(strings.ToLower(alpha)); err != nil {
		t.Errorf("CNPJ alfanumérico recusado: %v", err)
	}
	wrong := []byte(valid)
	wrong[10] = '0' + (wrong[10]-'0'+1)%10
	for name, c := range map[string][2]string{
		"vazia": {"", "INVALID_ACCESS_KEY"}, "curta": {valid[:43], "INVALID_ACCESS_KEY"}, "dígito": {string(wrong), "INVALID_ACCESS_KEY"},
		"letra fora do CNPJ": {"A" + valid[1:], "INVALID_ACCESS_KEY"}, "unicode": {strings.Repeat("é", 22), "INVALID_ACCESS_KEY"},
		"modelo 55": {makeKey("13", cnpj, "55", "1"), "MODEL_NOT_SUPPORTED"},
	} {
		if _, err := ParseAccessKey(c[0]); code(err) != c[1] {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestQRCode(t *testing.T) {
	on, off := makeKey("13", cnpj, "65", "1"), makeKey("13", cnpj, "65", "9")
	const base = "https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p="
	for name, raw := range map[string]string{
		"v2": base + on + "|2|1|1|ABCDEF", "v2 http": "http" + strings.TrimPrefix(base, "https") + on + "|2|1|1|ABCDEF",
		"v2 codificado": base + on + "%7C2%7C1%7C1%7CABCDEF", "v3": base + on + "|3|1",
	} {
		if q, err := ParseQRCode(raw); err != nil || string(q.Key) != on || q.IssueDate != "" || q.Total != "" {
			t.Errorf("%s: %+v %v", name, q, err)
		}
	}
	for name, raw := range map[string]string{"v2": base + off + "|2|1|24|10.50|6469|1|ABC", "v3": base + off + "|3|1|24|10.50|||c2ln+/8="} {
		if q, err := ParseQRCode(raw); err != nil || q.IssueDate != "2026-12-24" || q.Total != "10.50" {
			t.Errorf("contingência %s: %+v %v", name, q, err)
		}
	}
	for name, c := range map[string][2]string{
		"texto": {"olá", "INVALID_QR_CODE"}, "sem parâmetro": {"https://sistemas.sefaz.am.gov.br/", "INVALID_QR_CODE"},
		"esquema": {"javascript:alert(1)?p=" + on + "|3|1", "INVALID_QR_CODE"}, "credencial": {strings.Replace(base, "//", "//a@", 1) + on + "|3|1", "INVALID_QR_CODE"},
		"porta": {strings.Replace(base, ".br/", ".br:22/", 1) + on + "|3|1", "INVALID_QR_CODE"}, "versão": {base + on + "|9|1", "INVALID_QR_CODE"},
		"formato de contingência em nota on-line": {base + on + "|3|1|24|10.50|||x", "INVALID_QR_CODE"},
		"dia inexistente":                         {base + off + "|2|1|32|10.50|6469|1|ABC", "INVALID_QR_CODE"}, "valor": {base + off + "|2|1|24|10,5|6469|1|ABC", "INVALID_QR_CODE"},
		"homologação": {base + on + "|3|2", "NOT_PRODUCTION"}, "enorme": {base + strings.Repeat("x", 3000), "INVALID_QR_CODE"},
	} {
		if _, err := ParseQRCode(c[0]); code(err) != c[1] {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func sampleXML(key string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><nfeProc versao="4.00" xmlns="http://www.portalfiscal.inf.br/nfe"><NFe><infNFe versao="4.00" Id="NFe` + key + `">
<ide><cUF>13</cUF><mod>65</mod><serie>1</serie><nNF>123</nNF><dhEmi>2026-12-24T23:30:00-04:00</dhEmi><tpAmb>1</tpAmb></ide>
<emit><CNPJ>11222333000181</CNPJ><xNome>Mercado Fictício Ltda</xNome><xFant>Mercado Exemplo</xFant><enderEmit><xMun>Manaus</xMun><UF>AM</UF></enderEmit><IE>123</IE></emit>
<dest><CPF>00000000191</CPF></dest>
<det nItem="1"><prod><cProd>1</cProd><cEAN>SEM GTIN</cEAN><xProd>Café &amp; açúcar</xProd><NCM>09012100</NCM><CFOP>5102</CFOP><uCom>UN</uCom><qCom>2.0000</qCom><vUnCom>5.1000000000</vUnCom><vProd>10.20</vProd><vDesc>0.20</vDesc><indTot>1</indTot></prod>
<imposto><vTotTrib>1.50</vTotTrib><ICMS><ICMS00><orig>0</orig><CST>00</CST><vBC>10.00</vBC><pICMS>20.0000</pICMS><vICMS>2.00</vICMS></ICMS00></ICMS><PIS><PISNT><CST>07</CST></PISNT></PIS>
<IBSCBS><CST>000</CST><cClassTrib>000001</cClassTrib><gIBSCBS><vBC>10.00</vBC><gIBSUF><pIBSUF>0.1000</pIBSUF><vIBSUF>0.01</vIBSUF></gIBSUF><gCBS><pCBS>0.9000</pCBS><vCBS>0.09</vCBS></gCBS></gIBSCBS></IBSCBS>
<NOVO><a>1</a><a>2</a><a>3</a></NOVO></imposto></det>
<det nItem="2"><prod><cProd>2</cProd><cEAN>7890000000000</cEAN><xProd>Sacola</xProd><uCom>UN</uCom><qCom>1</qCom><vUnCom>0.10</vUnCom><vProd>0.10</vProd><indTot>1</indTot></prod><imposto><ICMS><ICMSSN102><orig>0</orig><CSOSN>102</CSOSN></ICMSSN102></ICMS></imposto></det>
<total><ICMSTot><vProd>10.30</vProd><vDesc>0.20</vDesc><vNF>10.10</vNF><vTotTrib>1.50</vTotTrib></ICMSTot></total><pag><detPag><tPag>01</tPag><vPag>20.00</vPag></detPag><vTroco>9.90</vTroco></pag></infNFe>
<Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo><Reference><DigestValue>abc=</DigestValue></Reference></SignedInfo></Signature></NFe>
<protNFe><infProt><tpAmb>1</tpAmb><chNFe>` + key + `</chNFe><dhRecbto>2026-12-24T23:30:05-04:00</dhRecbto><nProt>113260000000001</nProt><digVal>abc=</digVal><cStat>100</cStat></infProt></protNFe></nfeProc>`
}

func TestParseXML(t *testing.T) {
	key := makeKey("13", cnpj, "65", "1")
	id, c, err := ParseXML([]byte("\xef\xbb\xbf" + sampleXML(key)))
	if err != nil {
		t.Fatal(err)
	}
	// 23h30 em Manaus já é dia 25 em UTC: vale a data local do documento.
	if id.AccessKey != key || *id.IssueDate != "2026-12-24" || *id.Total != "10.10" || id.IssuerTaxID != cnpj {
		t.Errorf("%+v", id)
	}
	if len(c.Items) != 2 || len(c.Parties) != 2 || len(c.Payments) != 1 || len(c.Warnings) != 0 || *c.Change != "9.90" || c.Authorization == nil {
		t.Fatalf("%+v", c)
	}
	if i := c.Items[0]; i.Description != "Café & açúcar" || i.GTIN != nil || i.UnitPrice != "5.1000000000" || *i.ApproxTaxes != "1.50" || !i.IncludedInTotal {
		t.Errorf("%+v", i)
	}
	var got []string
	for _, x := range c.Items[0].Taxes {
		s := x.Tax
		if x.SituationCode != nil {
			s += ":" + *x.SituationCode
		}
		if x.Amount != nil {
			s += "=" + string(*x.Amount)
		}
		got = append(got, s)
	}
	if s := strings.Join(got, " "); s != "ICMS:00=2.00 PIS:07 IBS_UF:000=0.01 CBS:000=0.09 NOVO" {
		t.Errorf("tributos: %s", s)
	}
	if d := string(c.Items[0].Taxes[4].Details); d != `{"a":["1","2","3"]}` {
		t.Errorf("detalhes: %s", d)
	}
	if s := c.Items[1].Taxes[0].SituationCode; s == nil || *s != "102" {
		t.Error("CSOSN não lido")
	}
}

func TestParseXMLVariations(t *testing.T) {
	key := makeKey("13", cnpj, "65", "1")
	valid := sampleXML(key)
	edit := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(valid) }

	_, c, err := ParseXML([]byte(edit("<vProd>10.30</vProd>", "<vProd>99.00</vProd>")))
	if err != nil || len(c.Warnings) != 1 {
		t.Errorf("divergência de total deveria gerar aviso: %v %v", c.Warnings, err)
	}
	for _, status := range []string{"110", "101"} {
		if _, c, err := ParseXML([]byte(edit("<cStat>100", "<cStat>"+status))); err != nil || c.Authorization != nil {
			t.Errorf("cStat %s não comprova autorização: %v", status, err)
		}
	}
	bare := valid[strings.Index(valid, "<NFe>"):strings.Index(valid, "<protNFe>")]
	bare = strings.Replace(bare, "<NFe>", `<NFe xmlns="http://www.portalfiscal.inf.br/nfe">`, 1)
	if _, c, err := ParseXML([]byte(bare)); err != nil || c.Authorization != nil {
		t.Errorf("NFe sem protocolo: %v", err)
	}

	head := `<?xml version="1.0" encoding="UTF-8"?>`
	for name, x := range map[string][2]string{
		"vazio": {"", "INVALID_XML"}, "não é XML": {"texto", "INVALID_XML"}, "outro XML": {"<a/>", "INVALID_XML"}, "truncado": {valid[:900], "INVALID_XML"},
		"XXE":                  {strings.Replace(edit("Sacola", "&x;"), head, head+`<!DOCTYPE a [<!ENTITY x SYSTEM "file:///etc/passwd">]>`, 1), "INVALID_XML"},
		"entidades em cascata": {strings.Replace(valid, head, head+`<!DOCTYPE a [<!ENTITY a "aaaa"><!ENTITY b "&a;&a;&a;">]>`, 1), "INVALID_XML"},
		"aninhamento":          {edit("Sacola", strings.Repeat("<a>", 100)+strings.Repeat("</a>", 100)), "INVALID_XML"},
		"duas raízes":          {valid + "<a/>", "INVALID_XML"}, "homologação": {edit("<tpAmb>1", "<tpAmb>2"), "NOT_PRODUCTION"},
		"valor negativo": {edit("<vNF>10.10", "<vNF>-10.10"), "INVALID_XML"}, "número diferente": {edit("<nNF>123", "<nNF>124"), "XML_KEY_MISMATCH"},
		"emitente diferente":       {edit("<emit><CNPJ>11222333000181", "<emit><CNPJ>11222333000182"), "XML_KEY_MISMATCH"},
		"mês diferente":            {edit("<dhEmi>2026-12", "<dhEmi>2026-11"), "XML_KEY_MISMATCH"},
		"protocolo alheio":         {edit("<chNFe>"+key, "<chNFe>"+publishedKey), "XML_PROTOCOL_MISMATCH"},
		"nome gigante":             {edit("Sacola", strings.Repeat("a", 301)), "INVALID_XML"},
		"texto gigante no tributo": {edit("<a>1</a>", "<a>"+strings.Repeat("1", 501)+"</a>"), "INVALID_XML"},
		"digest divergente":        {edit("<digVal>abc=", "<digVal>xyz="), "XML_PROTOCOL_MISMATCH"},
	} {
		if _, _, err := ParseXML([]byte(x[0])); code(err) != x[1] {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add(sampleXML(makeKey("13", cnpj, "65", "1")))
	f.Add("https://sistemas.sefaz.am.gov.br/?p=" + publishedKey + "|3|1")
	f.Fuzz(func(_ *testing.T, s string) {
		ParseAccessKey(s)
		ParseQRCode(s)
		ParseXML([]byte(s))
	})
}

// Um arquivo no limite de tamanho não pode ocupar o servidor por muito tempo.
func TestParseXMLWorstCase(t *testing.T) {
	valid := sampleXML(makeKey("13", cnpj, "65", "1"))
	const size = 2 << 20
	for name, x := range map[string]string{
		"pagamentos":         strings.Replace(valid, "<vTroco>", strings.Repeat("<detPag><tPag>01</tPag><vPag>1</vPag></detPag>", size/50)+"<vTroco>", 1),
		"grupos repetidos":   strings.Replace(valid, "<a>1</a>", strings.Repeat("<a/>", size/4), 1),
		"grupos de tributos": strings.Replace(valid, "<NOVO>", strings.Repeat("<IS><x/></IS>", size/13)+"<NOVO>", 1),
		"itens":              strings.Replace(valid, "<total>", strings.Repeat("<det/>", size/6)+"<total>", 1),
		"atributos":          strings.Replace(valid, "<NOVO>", "<NOVO "+strings.Repeat(`a="" `, size/5)+">", 1),
	} {
		start := time.Now()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, c, err := ParseXML([]byte(x))
		runtime.ReadMemStats(&after)
		if used := (after.TotalAlloc - before.TotalAlloc) >> 20; used > 150 {
			t.Errorf("%s: %d MB alocados", name, used)
		}
		if err == nil && (len(c.Items[0].Taxes) > 3*maxTaxGroups || len(c.Payments) > maxPayments) {
			t.Errorf("%s: registros demais", name)
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: %s", name, d)
		} else {
			t.Logf("%s: %s, %v", name, d.Round(time.Millisecond), code(err))
		}
	}
}
