package domain

import "testing"

func TestPrintedAccessKey(t *testing.T) {
	const want = "13261111222333000181650010000001231123456782"
	full := Printed{TaxID: "11.222.333/0001-81", IssuedAt: "21/11/2026 17:48:28", Series: "001", Number: "000000123"}
	with := func(key string, change func(*Printed)) Printed {
		p := full
		p.Key = key
		if change != nil {
			change(&p)
		}
		return p
	}
	for name, p := range map[string]Printed{
		"chave inteira":                {Key: "1326 1111 2223 3300 0181 6500 1000 0001 2311 2345 6782"},
		"começo apagado":               with("???? ???? 2223 3300 0181 6500 1000 0001 2311 2345 6782", nil),
		"CNPJ lido errado":             with("1326 1111 2228 3300 0181 6500 1000 0001 2311 2345 6782", nil),
		"um grupo a menos":             with("1326 1111 2223 0181 6500 1000 0001 2311 2345 6782", nil),
		"série e número sem zeros":     with("1326 1111 2223 3300 0181 65?? ?0?0 ?001 2311 2345 6782", func(p *Printed) { p.Series, p.Number = "1", "123" }),
		"data só com o fim do ano":     with("13?? 1111 2223 3300 0181 6500 1000 0001 2311 2345 6782", func(p *Printed) { p.IssuedAt = "21/11/26" }),
		"campo ausente, chave legível": with("1326 1111 2223 3300 0181 6500 1000 00?1 2311 2345 6782", func(p *Printed) { p.Series = "" }),
	} {
		if k, ok := p.AccessKey(); !ok || k != want {
			t.Errorf("%s: %q %v", name, k, ok)
		}
	}
	for name, p := range map[string]Printed{
		"vazia":                   full,
		"código numérico apagado": with("1326 1111 2223 3300 0181 6500 1000 0001 2311 23?5 6782", nil),
		"código numérico errado":  with("1326 1111 2223 3300 0181 6500 1000 0001 2311 2346 6782", nil),
		"CNPJ errado no cupom":    with("???? ???? ???? ???? ???? 6500 1000 0001 2311 2345 6782", func(p *Printed) { p.TaxID = "11.222.334/0001-81" }),
	} {
		if k, ok := p.AccessKey(); ok {
			t.Errorf("%s: aceitou %q", name, k)
		}
	}
}
