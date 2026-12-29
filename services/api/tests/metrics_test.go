package tests

import (
	"fmt"
	"strings"
	"testing"
)

// note troca a data, o valor, o emitente e o pagamento do cupom de exemplo.
func note(n int, date, issuer, total, pay string) string {
	k := key("13", n, "1")
	x := strings.ReplaceAll(nfceXML(k, n, true), "2026-12-24", date)
	x = strings.ReplaceAll(x, "<vNF>3.33</vNF>", "<vNF>"+total+"</vNF>")
	x = strings.ReplaceAll(x, "<detPag><tPag>17</tPag><vPag>3.33</vPag></detPag>", pay)
	return strings.ReplaceAll(x, "<xNome>Mercado Ficticio</xNome>", "<xNome>"+issuer+"</xNome>")
}

func paid(method, amount string) string {
	return "<detPag><tPag>" + method + "</tPag><vPag>" + amount + "</vPag></detPag>"
}

func TestMetrics(t *testing.T) {
	e := setup(t)
	c := e.register()
	ws := c.workspace()
	r := c.upload(ws,
		note(1, "2026-12-01", "Mercado", "50.10", paid("17", "50.10")),
		note(2, "2026-12-31", "Mercado", "20.05", paid("01", "30.00")+"<vTroco>9.95</vTroco>"),
		note(3, "2026-12-31", "Mercado", "1.00", paid("17", "1.00")),
	)
	c.expect(200, "", r)
	c.capture(ws, "access_key", key("13", 4, "1")) // só identificada: sem dia e sem valor
	get := func(query string) m {
		t.Helper()
		return c.expect(200, "", c.in(ws, "GET", "/accounting/metrics"+query, nil)).body
	}
	check := func(got m, want map[string]any) {
		t.Helper()
		for k, v := range want {
			if fmt.Sprint(got[k]) != fmt.Sprint(v) {
				t.Errorf("%s = %v, esperado %v", k, got[k], v)
			}
		}
	}

	month := get("?from=2026-12-01&to=2026-12-31")
	check(month, map[string]any{"by": "day", "documentCount": 4, "totalAmount": "71.15", "averageAmount": "23.72", "withoutTotalCount": 1, "withoutDateCount": 1,
		"withoutDateAmount": "0.00", "cancelledCount": 0, "issuerCount": 1,
		"payments": "[map[documentCount:2 method:17 totalAmount:51.10] map[documentCount:1 method:01 totalAmount:20.05]]"})
	series := month["series"].([]any)
	if len(series) != 31 || fmt.Sprint(series[30]) != "map[documentCount:2 start:2026-12-31 totalAmount:21.05]" || fmt.Sprint(series[1]) != "map[documentCount:0 start:2026-12-02 totalAmount:0.00]" {
		t.Errorf("%v", series)
	}
	// 01/12/2026 é terça, e 31/12, quinta. A nota só identificada não tem dia nem hora.
	week := month["weekdays"].([]any)
	if len(week) != 7 || fmt.Sprint(week[1]) != "map[documentCount:1 totalAmount:50.10 weekday:2]" || fmt.Sprint(week[3]) != "map[documentCount:2 totalAmount:21.05 weekday:4]" || fmt.Sprint(week[6]) != "map[documentCount:0 totalAmount:0.00 weekday:7]" {
		t.Errorf("%v", week)
	}
	hours, counted := month["hours"].([]any), 0.0
	for _, h := range hours {
		counted += h.(m)["documentCount"].(float64)
	}
	if len(hours) != 24 || counted != 3 || month["withoutTimeCount"] != 1.0 {
		t.Errorf("%v", hours)
	}
	weeks := get("?from=2026-12-01&to=2026-12-31&by=week")["series"].([]any)
	if len(weeks) != 5 || fmt.Sprint(weeks[0]) != "map[documentCount:1 start:2026-11-30 totalAmount:50.10]" || fmt.Sprint(weeks[4]) != "map[documentCount:2 start:2026-12-28 totalAmount:21.05]" {
		t.Errorf("%v", weeks)
	}
	if p := month["previous"].(m); p["from"] != "2026-11-01" || p["totalAmount"] != "0.00" {
		t.Errorf("%v", p)
	}

	// A nota sem dia só conta quando o mês inteiro está no intervalo.
	check(get("?from=2026-12-01&to=2026-12-30"), map[string]any{"documentCount": 1, "totalAmount": "50.10", "withoutDateCount": 0})
	check(get("?from=2026-12-02&to=2026-12-31"), map[string]any{"documentCount": 2, "totalAmount": "21.05"})
	year := get("?from=2026-01-01&to=2026-12-31")
	check(year, map[string]any{"by": "month", "totalAmount": "71.15"})
	if s := year["series"].([]any); len(s) != 12 || s[11].(m)["totalAmount"] != "71.15" || s[11].(m)["documentCount"] != 4.0 {
		t.Errorf("%v", s)
	}
	all := get("?by=year")
	check(all, map[string]any{"by": "year", "from": "2026-12-01", "previous": nil, "series": "[map[documentCount:4 start:2026-01-01 totalAmount:71.15]]"})

	check(get("?from=2026-12-01&to=2026-12-31&issuer=11222333000181"), map[string]any{"documentCount": 4})
	check(get("?from=2026-12-01&to=2026-12-31&issuer=00000000000000"), map[string]any{"documentCount": 0, "totalAmount": "0.00", "averageAmount": nil, "issuers": "[]", "payments": "[]"})
	check(get("?model=55&by=month"), map[string]any{"documentCount": 0})
	e.exec(`UPDATE fiscal_documents SET fiscal_status = 'cancelled', fiscal_status_source = 'x' WHERE workspace_id = $1 AND number = 1`, ws)
	check(get("?from=2026-12-01&to=2026-12-31"), map[string]any{"documentCount": 4, "totalAmount": "21.05", "cancelledCount": 1})

	for _, q := range []string{"?from=2026-12-01", "?from=2026-13-01&to=2026-12-01", "?from=2026-12-02&to=2026-12-01", "?by=hour", "?from=2020-01-01&to=2026-01-01&by=week", "?model=1", "?from=2024-01-01&to=2026-01-01&by=day", "?from=0001-01-01&to=9999-01-01"} {
		c.expect(400, "VALIDATION_FAILED", c.in(ws, "GET", "/accounting/metrics"+q, nil))
	}
	options := c.expect(200, "", c.in(ws, "GET", "/accounting/metrics/options", nil)).body
	check(options, map[string]any{"competences": "[2026-12]", "models": "[65]", "issuers": "[map[name:Mercado taxId:11222333000181]]"})

	other := e.register()
	for _, p := range []string{"/accounting/metrics", "/accounting/metrics/options"} {
		other.expect(404, "NOT_FOUND", other.in(ws, "GET", p, nil))
	}
	check(other.expect(200, "", other.in(other.workspace(), "GET", "/accounting/metrics", nil)).body, map[string]any{"documentCount": 0, "totalAmount": "0.00"})
}

func TestDeleteWorkspace(t *testing.T) {
	e := setupEmpty(t)
	dev, a := e.develop(), e.verified()
	ws, kept := a.workspace(), dev.workspace()
	a.upload(ws, nfceXML(key("13", 1, "1"), 1, true))
	dev.upload(kept, nfceXML(key("13", 1, "1"), 1, true))
	files := e.storedFiles()
	a.expect(200, "", a.closePeriod(ws, a.periodPath(ws)))
	pkg := a.packages(ws)[0].(m)["id"].(string)
	a.expect(201, "", a.in(ws, "POST", "/accounting/packages/"+pkg+"/shares", m{"recipientEmail": "contador@exemplo.com"}))
	name := a.expect(200, "", a.do("GET", "/workspaces/"+ws, nil)).str("name")

	a.expect(403, "DEVELOP_REQUIRED", a.do("DELETE", "/workspaces/"+ws, m{"name": name}))
	e.exec(`UPDATE users SET system_role = 'super_admin' WHERE email = $1`, a.email)
	a.expect(403, "DEVELOP_REQUIRED", a.do("DELETE", "/workspaces/"+ws, m{"name": name}))
	e.exec(`UPDATE users SET system_role = NULL WHERE email = $1`, a.email)
	dev.expect(400, "VALIDATION_FAILED", dev.do("DELETE", "/workspaces/"+ws, m{"name": "outro"}))
	e.exec(`UPDATE fiscal_periods SET status = 'closing', closing_id = id, closed_at = NULL, closed_by = NULL WHERE workspace_id = $1`, ws)
	dev.expect(409, "PERIOD_CLOSING", dev.do("DELETE", "/workspaces/"+ws, m{"name": name}))
	e.exec(`UPDATE fiscal_periods SET status = 'open', closing_id = NULL WHERE workspace_id = $1`, ws)

	dev.expect(204, "", dev.do("DELETE", "/workspaces/"+ws, m{"name": name}))
	dev.expect(404, "NOT_FOUND", dev.do("DELETE", "/workspaces/"+ws, m{"name": name}))
	if n := e.count(`SELECT (SELECT count(*) FROM fiscal_documents WHERE workspace_id = $1) + (SELECT count(*) FROM accounting_packages WHERE workspace_id = $1) + (SELECT count(*) FROM share_links WHERE workspace_id = $1) + (SELECT count(*) FROM audit_logs WHERE workspace_id = $1)`, ws); n != 0 {
		t.Errorf("sobraram %d registros", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE workspace_id IS NULL AND action = 'workspace.deleted' AND entity_id = $1`, ws); n != 1 {
		t.Errorf("%d registros de auditoria", n)
	}
	if n := e.storedFiles(); n != files-1 {
		t.Errorf("%d arquivos, esperado %d", n, files-1)
	}
	// A conta continua, e o outro workspace também.
	a.expect(200, "", a.do("GET", "/auth/me", nil))
	if n := len(dev.expect(200, "", dev.in(kept, "GET", "/nfce/documents", nil)).items()); n != 1 {
		t.Errorf("%d notas no outro workspace", n)
	}
	a.expect(201, "", a.do("POST", "/workspaces", m{"name": "Novo"}))
}
