package tests

import (
	"testing"
)

func TestDeleteManyDocuments(t *testing.T) {
	e := setup(t)
	a, viewer, b := e.verified(), e.verified(), e.verified()
	ws := a.workspace()
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": viewer.email, "role": "viewer"}))
	const path = "/nfce/documents/delete"
	list := func(query string) []any {
		return a.expect(200, "", a.in(ws, "GET", "/nfce/documents"+query, nil)).items()
	}
	del := func(c *client, body m) response { return c.in(ws, "POST", path, body) }
	result := func(r response, count, skipped float64) {
		t.Helper()
		a.expect(200, "", r)
		if r.body["count"] != count || r.body["skipped"] != skipped {
			t.Errorf("%v, esperado %v e %v", r.body, count, skipped)
		}
	}
	a.expect(200, "", a.upload(ws, nfceXML(key("13", 1, "1"), 1, true)))
	for n := 2; n <= 5; n++ {
		a.expect(201, "", a.capture(ws, "access_key", key("13", n, "1")))
	}
	b.expect(201, "", b.capture(b.workspace(), "access_key", key("13", 9, "1")))
	id := func(i int) string { return list("")[i].(m)["id"].(string) }

	for _, bad := range []m{{}, {"ids": []string{}}, {"ids": []string{id(0)}, "filter": m{}}, {"ids": []string{"x"}, "expected": 1}, {"filter": m{}},
		{"filter": m{"status": "x"}, "dryRun": true}, {"ids": make([]string, 1001), "dryRun": true}} {
		a.expect(400, "VALIDATION_FAILED", del(a, bad))
	}
	viewer.expect(403, "FORBIDDEN", del(viewer, m{"filter": m{}, "dryRun": true}))
	b.expect(404, "NOT_FOUND", del(b, m{"filter": m{}, "dryRun": true}))
	// Uma nota de outro workspace não é alcançada.
	result(b.in(b.workspace(), "POST", path, m{"ids": []string{id(0)}, "dryRun": true}), 0, 0)

	// Pelo filtro, só o que ele mostra; se a lista mudou, nada sai.
	result(del(a, m{"filter": m{"status": "identified"}, "ids": []string{}, "dryRun": true}), 4, 0)
	a.expect(409, "SELECTION_CHANGED", del(a, m{"filter": m{"status": "identified"}, "expected": 3}))
	if len(list("")) != 5 {
		t.Fatal("notas apagadas sem confirmação")
	}
	result(del(a, m{"ids": []string{id(0)}, "expected": 1}), 1, 0)
	result(del(a, m{"filter": m{"status": "identified"}, "expected": 3}), 3, 0)
	if left := list(""); len(left) != 1 || left[0].(m)["processingStatus"] != "retrieved" {
		t.Errorf("%v", left)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE action = 'document.deleted' AND workspace_id = $1 AND metadata->'document'->>'accessKey' <> ''`, ws); n != 4 {
		t.Errorf("%d exclusões na auditoria", n)
	}

	// As de um mês fechado ficam.
	period := a.periodPath(ws)
	a.expect(200, "", a.closePeriod(ws, period))
	result(del(a, m{"filter": m{}, "dryRun": true}), 0, 1)
	result(del(a, m{"filter": m{}, "expected": 0}), 0, 1)
	a.expect(200, "", a.in(ws, "POST", period+"/reopen", nil))
	result(del(a, m{"filter": m{}, "expected": 1}), 1, 0)
	if len(list("")) != 0 || e.count(`SELECT count(*) FROM fiscal_documents`) != 1 {
		t.Error("sobrou nota ou saiu a de outro workspace")
	}
	// O pacote entregue continua inteiro.
	a.unzip(ws, a.packages(ws)[0].(m))
}

func TestBulkShares(t *testing.T) {
	e := setup(t)
	a, member, b := e.verified(), e.verified(), e.verified()
	ws := a.workspace()
	a.expect(201, "", a.do("POST", "/workspaces/"+ws+"/members", m{"email": member.email, "role": "member"}))
	pkg, first, token := a.shared(ws, nil)
	b.shared(b.workspace(), nil)
	for _, email := range []string{"ana@exemplo.com", "bia@exemplo.com", "caio@exemplo.com"} {
		a.expect(201, "", a.in(ws, "POST", "/accounting/packages/"+pkg["id"].(string)+"/shares", m{"recipientEmail": email}))
	}
	x := e.enter(token)
	list := func(query string) int { return len(a.expect(200, "", a.in(ws, "GET", "/shares"+query, nil)).items()) }
	do := func(c *client, body m) response { return c.in(ws, "POST", "/shares/bulk", body) }
	result := func(r response, count, skipped float64) {
		t.Helper()
		a.expect(200, "", r)
		if r.body["count"] != count || r.body["skipped"] != skipped {
			t.Errorf("%v, esperado %v e %v", r.body, count, skipped)
		}
	}
	a.expect(400, "VALIDATION_FAILED", do(a, m{"action": "x", "filter": m{}, "dryRun": true}))
	a.expect(400, "VALIDATION_FAILED", do(a, m{"action": "delete", "filter": m{"status": "x"}, "dryRun": true}))
	a.expect(400, "VALIDATION_FAILED", a.in(ws, "GET", "/shares?competence=2026", nil))
	member.expect(403, "FORBIDDEN", do(member, m{"action": "delete", "filter": m{}, "dryRun": true}))
	b.expect(404, "NOT_FOUND", do(b, m{"action": "delete", "filter": m{}, "dryRun": true}))
	result(b.in(b.workspace(), "POST", "/shares/bulk", m{"action": "delete", "ids": []any{first["id"]}, "dryRun": true}), 0, 0)

	e.exec(`UPDATE share_links SET expires_at = now() WHERE recipient_email = 'ana@exemplo.com'`)
	if list("") != 4 || list("?status=active") != 3 || list("?status=ended") != 1 || list("?status=expired") != 1 || list("?q=BIA") != 1 || list("?competence=2026-12") != 4 || list("?competence=2026-11") != 0 {
		t.Error("filtros da lista")
	}
	a.expect(409, "SELECTION_CHANGED", do(a, m{"action": "revoke", "filter": m{}, "expected": 4}))
	result(do(a, m{"action": "revoke", "filter": m{}, "dryRun": true}), 3, 1)
	x.expect(200, "", x.call("GET", "/accounting-package", nil))
	result(do(a, m{"action": "revoke", "ids": []any{first["id"]}, "expected": 1}), 1, 0)
	x.expect(401, "SHARE_UNAUTHENTICATED", x.call("GET", "/accounting-package", nil))

	result(do(a, m{"action": "delete", "filter": m{"status": "ended"}, "expected": 2}), 2, 0)
	if list("") != 2 || list("?status=active") != 2 {
		t.Error("deveriam restar só os ativos")
	}
	x.expect(401, "SHARE_UNAUTHENTICATED", x.call("GET", "/accounting-package", nil))
	if n := e.count(`SELECT count(*) FROM share_access_logs WHERE share_id = $1`, first["id"]); n != 0 {
		t.Errorf("%d acessos do link apagado", n)
	}
	result(do(a, m{"action": "delete", "filter": m{}, "expected": 2}), 2, 0)
	if e.count(`SELECT count(*) FROM share_links`) != 1 || e.count(`SELECT count(*) FROM audit_logs WHERE action = 'share.deleted'`) != 4 || e.count(`SELECT count(*) FROM audit_logs WHERE action = 'share.revoked'`) != 1 {
		t.Error("links ou auditoria")
	}
	e.runJobs() // um código pedido para um link apagado não derruba a fila
}
