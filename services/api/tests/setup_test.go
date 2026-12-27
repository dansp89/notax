package tests

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestSetupCreatesFirstAccount(t *testing.T) {
	e := setupEmpty(t)
	c := e.client()
	in := m{"name": "Develop", "email": "Dev@Exemplo.com", "password": password, "clientType": "mobile"}
	if r := c.expect(200, "", c.do("GET", "/setup", nil)); r.body["required"] != true {
		t.Error("a instalação vazia deve pedir a primeira conta")
	}
	c.expect(409, "SETUP_REQUIRED", c.do("POST", "/auth/register", m{"name": "Ana", "email": "ana@exemplo.com", "password": password}))
	fieldError(t, c.do("POST", "/setup", in), "setupCode")
	in["setupCode"] = "AAAA-AAAA-AAAA-AAAA"
	fieldError(t, c.do("POST", "/setup", in), "setupCode")
	fieldError(t, c.do("POST", "/setup", m{"name": "", "email": "x", "password": "curta", "setupCode": setupCode()}), "name")
	if n := e.count(`SELECT count(*) FROM users`); n != 0 {
		t.Fatal("conta criada sem o código")
	}
	in["setupCode"] = " " + strings.ToLower(strings.ReplaceAll(setupCode(), "-", "")) + " "

	r := c.expect(201, "", c.do("POST", "/setup", in))
	c.token = r.str("token")
	me := c.expect(200, "", c.do("GET", "/auth/me", nil))
	if me.str("systemRole") != "develop" || me.body["emailVerified"] != true || me.str("email") != "dev@exemplo.com" {
		t.Errorf("%v", me.body)
	}
	c.workspace() // o workspace inicial existe
	if n := e.count(`SELECT count(*) FROM jobs`); n != 0 {
		t.Error("a conta inicial não deve depender de e-mail")
	}

	other := e.client()
	if r := other.expect(200, "", other.do("GET", "/setup", nil)); r.body["required"] != false {
		t.Error("a instalação já foi concluída")
	}
	other.expect(409, "SETUP_DONE", other.do("POST", "/setup", m{"name": "Outra", "email": "outra@exemplo.com", "password": password}))
	if me := e.register(); me.expect(200, "", me.do("GET", "/auth/me", nil)).body["systemRole"] != nil {
		t.Error("contas comuns não têm papel na instalação")
	}
}

func TestSimultaneousSetup(t *testing.T) {
	e := setupEmpty(t)
	statuses := make([]int, 6)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Go(func() {
			statuses[i] = e.client().do("POST", "/setup", m{"name": "Dev", "email": fmt.Sprintf("dev%d@exemplo.com", i), "password": password, "setupCode": setupCode()}).status
		})
	}
	wg.Wait()
	slices.Sort(statuses)
	if statuses[0] != 201 || statuses[1] != 409 || statuses[5] != 409 || e.count(`SELECT count(*) FROM users`) != 1 {
		t.Errorf("só uma conta inicial pode existir: %v", statuses)
	}
}
