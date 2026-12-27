package demo

import (
	"fmt"
	"html"
	"math/rand/v2"
	"strings"
	"time"

	"notax/api/internal/modules/nfce/domain"
)

// manaus não depende da base de fusos, ausente na imagem.
var manaus = time.FixedZone("-04", -4*60*60)

// Tudo aqui é fictício. Os valores são inteiros: centavos e milésimos.

type product struct {
	code, gtin, name, ncm, unit string
	price                       int64 // centavos
}

type store struct {
	name, trade, street, district, city string
	products                            []product
	number                              int // última nota emitida
}

// taxID é um CNPJ com letras, com dígitos verificadores corretos.
func (s *store) taxID(index int) string {
	base := fmt.Sprintf("%s%d0001", domain.DemoIssuer, index+1)
	for range 2 {
		sum, weight := 0, 2
		for i := len(base) - 1; i >= 0; i-- {
			sum += int(base[i]-'0') * weight
			if weight++; weight > 9 {
				weight = 2
			}
		}
		base += checkDigit(sum)
	}
	return base
}

func checkDigit(sum int) string {
	if r := sum % 11; r > 1 {
		return fmt.Sprint(11 - r)
	}
	return "0"
}

func stores() []*store {
	return []*store{
		{name: "SUPERMERCADO EXEMPLO DO NORTE LTDA", trade: "Super Exemplo", street: "AV DAS AMOSTRAS, 1200", district: "CENTRO", city: "MANAUS", products: []product{
			{"1001", "", "ARROZ BRANCO TIPO 1 5KG", "10063021", "UN", 2899}, {"1002", "", "FEIJAO CARIOCA 1KG", "07133399", "UN", 849},
			{"1003", "", "ACUCAR CRISTAL 1KG", "17019900", "UN", 479}, {"1004", "", "CAFE TORRADO 500G", "09012100", "UN", 1890},
			{"1005", "", "OLEO DE SOJA 900ML", "15079011", "UN", 799}, {"1006", "", "LEITE INTEGRAL 1L", "04012010", "UN", 629},
			{"1007", "", "TOMATE", "07020000", "KG", 899}, {"1008", "", "QUEIJO COALHO", "04069020", "KG", 4590},
			{"1009", "", "FARINHA DE MANDIOCA", "11062000", "KG", 999}, {"1010", "", "FRANGO CONGELADO", "02071210", "KG", 1249},
			{"1011", "", "MACARRAO ESPAGUETE 500G", "19021900", "UN", 459}, {"1012", "", "MOLHO DE TOMATE 300G", "21032010", "UN", 329}}},
		{name: "LIMPA TUDO DEMONSTRACAO LTDA", trade: "Limpa Tudo", street: "RUA DO TESTE, 45", district: "FLORES", city: "MANAUS", products: []product{
			{"A10", "", "DETERGENTE NEUTRO 500ML", "34025000", "UN", 279}, {"A11", "", "SABAO EM PO 800G", "34025000", "UN", 1199},
			{"A12", "", "AGUA SANITARIA 1L", "28289011", "UN", 499}, {"A13", "", "PAPEL HIGIENICO 12 ROLOS", "48181000", "PC", 2190},
			{"A14", "", "SACO DE LIXO 100L", "39232190", "PC", 1590}, {"A15", "", "ALCOOL 70% 1L", "22071090", "UN", 1099}}},
		{name: "POSTO MODELO FICTICIO LTDA", trade: "Posto Modelo", street: "ROD FICTICIA, KM 8", district: "TARUMA", city: "MANAUS", products: []product{
			{"GC", "", "GASOLINA C COMUM", "27101259", "L", 729}, {"DS", "", "DIESEL S10", "27101921", "L", 698}, {"ET", "", "ETANOL HIDRATADO", "22071000", "L", 519}}},
		{name: "PAPELARIA RASCUNHO LTDA", trade: "Papelaria Rascunho", street: "RUA DOS CADERNOS, 77", district: "ADRIANOPOLIS", city: "MANAUS", products: []product{
			{"P1", "", "PAPEL A4 500 FOLHAS", "48025610", "PC", 2990}, {"P2", "", "CANETA AZUL", "96081000", "UN", 250},
			{"P3", "", "TONER PRETO COMPATIVEL", "84439933", "UN", 8990}, {"P4", "", "PASTA SUSPENSA", "48203000", "UN", 420}}},
		{name: "FARMACIA IMAGINARIA LTDA", trade: "Farmácia Imaginária", street: "AV DA SAUDE, 300", district: "CACHOEIRINHA", city: "MANAUS", products: []product{
			{"F1", "", "CURATIVO ADESIVO 40UN", "30051090", "CX", 1290}, {"F2", "", "LUVA DESCARTAVEL 100UN", "40151900", "CX", 3490}, {"F3", "", "SORO FISIOLOGICO 500ML", "30049099", "UN", 890}}},
		{name: "RESTAURANTE FAZ DE CONTA LTDA", trade: "Restaurante Faz de Conta", street: "TV DO SABOR, 12", district: "CENTRO", city: "MANACAPURU", products: []product{
			{"R1", "", "REFEICAO POR QUILO", "21069090", "KG", 6990}, {"R2", "", "REFRIGERANTE LATA", "22021000", "UN", 700}, {"R3", "", "SUCO DE CUPUACU", "20098990", "UN", 1200}}},
		{name: "MATERIAIS DE CONSTRUCAO PROTOTIPO LTDA", trade: "Protótipo Construções", street: "AV DO PROJETO, 900", district: "CIDADE NOVA", city: "MANAUS", products: []product{
			{"C1", "", "CIMENTO CP II 50KG", "25232910", "SC", 4690}, {"C2", "", "LAMPADA LED 9W", "85395200", "UN", 990}, {"C3", "", "TINTA ACRILICA 18L", "32091010", "UN", 28990}}},
	}
}

type line struct {
	product
	quantity int64 // milésimos
	discount int64
}

func (l line) gross() int64 { return (l.price*l.quantity + 500) / 1000 }

type payment struct {
	method string
	amount int64
}

type note struct {
	store          *store
	taxID          string
	key            string
	model          string
	number         int
	at             time.Time
	lines          []line
	payments       []payment
	change         int64
	recipient      string // CNPJ do comprador
	consumer       string // CPF, só na página
	noProtocol     bool
	wrongTotal     bool // a soma dos itens não bate
	notice         bool // a página traz um aviso
	hideChange     bool // a página mostra "NaN" no troco
	contingency    bool
	simple, reform bool // Simples Nacional; IBS e CBS
}

func (n *note) discount() (sum int64) {
	for _, l := range n.lines {
		sum += l.discount
	}
	return sum
}

func (n *note) products() (sum int64) {
	for _, l := range n.lines {
		sum += l.gross()
	}
	return sum
}

func (n *note) total() int64 { return n.products() - n.discount() }

func (n *note) approxTaxes() int64 { return n.total() * 24 / 100 }

// writer emite notas em sequência, sempre as mesmas para a mesma data.
type writer struct {
	stores []*store
	rand   *rand.Rand
	now    time.Time
}

func newWriter(now time.Time) *writer {
	return &writer{stores: stores(), rand: rand.New(rand.NewPCG(65, 13)), now: now.In(manaus)}
}

// day devolve um horário comercial do mês, que nunca passa de agora.
func (w *writer) day(monthsAgo, day int) time.Time {
	first := time.Date(w.now.Year(), w.now.Month(), 1, 0, 0, 0, 0, manaus).AddDate(0, -monthsAgo, 0)
	last := first.AddDate(0, 1, -1).Day()
	at := time.Date(first.Year(), first.Month(), min(day, last), 8+w.rand.IntN(11), w.rand.IntN(60), w.rand.IntN(60), 0, manaus)
	if at.After(w.now) {
		at = w.now.Truncate(time.Second)
	}
	return at
}

func (w *writer) note(store int, at time.Time, items int, change ...func(*note)) *note {
	s := w.stores[store]
	s.number++
	n := &note{store: s, taxID: s.taxID(store), model: domain.Model, number: 1000*(store+1) + s.number, at: at}
	for i := range items {
		p := s.products[(i+w.rand.IntN(2))%len(s.products)]
		q := int64(1+w.rand.IntN(6)) * 1000
		if p.unit == "KG" || p.unit == "L" {
			q = int64(250 + w.rand.IntN(9000))
		}
		n.lines = append(n.lines, line{product: p, quantity: q})
	}
	n.simple, n.reform = store%3 == 1, store == 0
	for _, f := range change {
		f(n)
	}
	if n.payments == nil {
		n.payments = []payment{{[]string{"17", "03", "04"}[w.rand.IntN(3)], n.total()}}
	}
	emission := "1"
	if n.contingency {
		emission = "9"
	}
	k := fmt.Sprintf("13%s%s%s001%09d%s%08d", at.Format("0601"), n.taxID, n.model, n.number, emission, w.rand.IntN(100_000_000))
	sum, weight := 0, 2
	for i := len(k) - 1; i >= 0; i-- {
		sum += int(k[i]-'0') * weight
		if weight++; weight > 9 {
			weight = 2
		}
	}
	n.key = k + checkDigit(sum)
	return n
}

// qr é o endereço impresso no cupom.
func (n *note) qr() string {
	p := n.key + "|2|1|1|DEMONSTRACAO"
	if n.contingency {
		p = fmt.Sprintf("%s|2|1|%02d|%s|64656d6f|1|DEMONSTRACAO", n.key, n.at.Day(), cents(n.total()))
	}
	return "https://sistemas.sefaz.am.gov.br/nfceweb/consultarNFCe.jsp?p=" + p
}

func cents(v int64) string { return fmt.Sprintf("%d.%02d", v/100, v%100) }

func (n *note) protocol() string { return fmt.Sprintf("113%s%010d", n.at.Format("06"), n.number) }

func (n *note) xml() []byte {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	const ns = `xmlns="http://www.portalfiscal.inf.br/nfe"`
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	if n.noProtocol {
		w(`<NFe %s>`, ns)
	} else {
		w(`<nfeProc versao="4.00" %s><NFe>`, ns)
	}
	w(`<infNFe versao="4.00" Id="NFe%s"><ide><cUF>13</cUF><natOp>VENDA DEMONSTRACAO</natOp><mod>%s</mod><serie>1</serie><nNF>%d</nNF><dhEmi>%s</dhEmi><tpAmb>1</tpAmb></ide>`,
		n.key, n.model, n.number, n.at.Format(time.RFC3339))
	w(`<emit><CNPJ>%s</CNPJ><xNome>%s</xNome><xFant>%s</xFant><enderEmit><xLgr>%s</xLgr><xBairro>%s</xBairro><xMun>%s</xMun><UF>AM</UF></enderEmit><IE>000000000</IE></emit>`,
		n.taxID, n.store.name, n.store.trade, n.store.street, n.store.district, n.store.city)
	if n.recipient != "" {
		w(`<dest><CNPJ>%s</CNPJ><xNome>EMPRESA DEMONSTRACAO LTDA</xNome><enderDest><xMun>MANAUS</xMun><UF>AM</UF></enderDest></dest>`, n.recipient)
	}
	for i, l := range n.lines {
		base := l.gross() - l.discount
		w(`<det nItem="%d"><prod><cProd>%s</cProd><cEAN>SEM GTIN</cEAN><xProd>%s</xProd><NCM>%s</NCM><CFOP>5102</CFOP><uCom>%s</uCom><qCom>%d.%03d0</qCom><vUnCom>%s00000000</vUnCom><vProd>%s</vProd>`,
			i+1, l.code, l.name, l.ncm, l.unit, l.quantity/1000, l.quantity%1000, cents(l.price), cents(l.gross()))
		if l.discount > 0 {
			w(`<vDesc>%s</vDesc>`, cents(l.discount))
		}
		w(`<indTot>1</indTot></prod><imposto><vTotTrib>%s</vTotTrib>`, cents(base*24/100))
		switch {
		case n.simple:
			w(`<ICMS><ICMSSN102><orig>0</orig><CSOSN>102</CSOSN></ICMSSN102></ICMS>`)
		case i%4 == 3:
			w(`<ICMS><ICMS60><orig>0</orig><CST>60</CST></ICMS60></ICMS>`)
		default:
			w(`<ICMS><ICMS00><orig>0</orig><CST>00</CST><vBC>%s</vBC><pICMS>20.0000</pICMS><vICMS>%s</vICMS></ICMS00></ICMS>`, cents(base), cents(base*20/100))
		}
		if !n.simple {
			w(`<PIS><PISAliq><CST>01</CST><vBC>%s</vBC><pPIS>1.6500</pPIS><vPIS>%s</vPIS></PISAliq></PIS><COFINS><COFINSAliq><CST>01</CST><vBC>%s</vBC><pCOFINS>7.6000</pCOFINS><vCOFINS>%s</vCOFINS></COFINSAliq></COFINS>`,
				cents(base), cents(base*165/10000), cents(base), cents(base*76/1000))
		}
		if n.reform {
			w(`<IBSCBS><CST>000</CST><cClassTrib>000001</cClassTrib><gIBSCBS><vBC>%s</vBC><gIBSUF><pIBSUF>0.1000</pIBSUF><vIBSUF>%s</vIBSUF></gIBSUF><gCBS><pCBS>0.9000</pCBS><vCBS>%s</vCBS></gCBS></gIBSCBS></IBSCBS>`,
				cents(base), cents(base/1000), cents(base*9/1000))
		}
		b.WriteString(`</imposto></det>`)
	}
	products := n.products()
	if n.wrongTotal {
		products += 150
	}
	w(`<total><ICMSTot><vProd>%s</vProd><vDesc>%s</vDesc><vNF>%s</vNF><vTotTrib>%s</vTotTrib></ICMSTot></total><pag>`,
		cents(products), cents(n.discount()), cents(products-n.discount()), cents(n.approxTaxes()))
	for _, p := range n.payments {
		w(`<detPag><tPag>%s</tPag><vPag>%s</vPag></detPag>`, p.method, cents(p.amount))
	}
	if n.change > 0 {
		w(`<vTroco>%s</vTroco>`, cents(n.change))
	}
	digest := n.key[len(n.key)-12:]
	w(`</pag></infNFe><Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo><Reference><DigestValue>%s</DigestValue></Reference></SignedInfo></Signature></NFe>`, digest)
	if !n.noProtocol {
		w(`<protNFe><infProt><tpAmb>1</tpAmb><chNFe>%s</chNFe><dhRecbto>%s</dhRecbto><nProt>%s</nProt><digVal>%s</digVal><cStat>100</cStat></infProt></protNFe></nfeProc>`,
			n.key, n.at.Add(5*time.Second).Format(time.RFC3339), n.protocol(), digest)
	}
	return []byte(b.String())
}

// brazilian escreve 1234567 milésimos ou centavos como 1.234,56.
func brazilian(v, unit int64, digits int) string {
	whole := fmt.Sprint(v / unit)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "." + whole[i:]
	}
	if v%unit == 0 && digits == 3 {
		return whole
	}
	return fmt.Sprintf("%s,%0*d", whole, digits, v%unit)
}

func reais(v int64) string { return brazilian(v, 100, 2) }

func formatTaxID(s string) string {
	return s[:2] + "." + s[2:5] + "." + s[5:8] + "/" + s[8:12] + "-" + s[12:]
}

// page imita a consulta pública do Amazonas, no formato que o NotaX lê.
func (n *note) page() []byte {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	b.WriteString(`<html><body><div id="avisos">`)
	if n.notice {
		b.WriteString("Aviso de demonstração: confira esta nota no site da SEFAZ.")
	}
	w(`</div><div class="txtTopo" id="u20">%s</div><div class="text">CNPJ: %s</div><div class="text">%s, %s, %s, AM</div><table id="tabResult">`,
		html.EscapeString(n.store.name), formatTaxID(n.taxID), n.store.street, n.store.district, n.store.city)
	for _, l := range n.lines {
		w(`<tr><td><span class="txtTit">%s - %s</span><span class="RCod">(Código: %s )</span><span class="Rqtd"><strong>Qtde.:</strong>%s</span><span class="RUN"><strong>UN: </strong>%s</span><span class="RvlUnit"><strong>Vl. Unit.:</strong> %s</span></td><td><span class="valor">%s</span></td></tr>`,
			html.EscapeString(l.name), l.unit, l.code, brazilian(l.quantity, 1000, 3), l.unit, reais(l.price), reais(l.gross()))
	}
	row := func(label, value string) { w(`<div><label>%s</label><span>%s</span></div>`, label, value) }
	w(`</table><div id="totalNota">`)
	row("Qtd. total de itens:", fmt.Sprint(len(n.lines)))
	if n.discount() > 0 {
		row("Valor total R$:", reais(n.products()))
		row("Descontos R$:", reais(n.discount()))
	}
	row("Valor a pagar R$:", reais(n.total()))
	row("Forma de pagamento:", "Valor pago R$:")
	names := map[string]string{"01": "Dinheiro", "03": "Cartão de Crédito", "04": "Cartão de Débito", "17": "PIX"}
	for _, p := range n.payments {
		row(names[p.method], reais(p.amount))
	}
	if n.hideChange {
		row("Troco", "NaN")
	} else {
		row("Troco", reais(n.change))
	}
	row("Informação dos Tributos Totais Incidentes (Lei Federal 12.741/2012) R$", reais(n.approxTaxes()))
	w(`</div><div id="infos"><h4>Informações gerais da Nota</h4><ul><li><strong>EMISSÃO NORMAL</strong><br><strong>Número: </strong>%d<strong> Série: </strong>1<strong> Emissão: </strong>%s - Via Consumidor<br><strong>Protocolo de Autorização: </strong>%s %s<br><strong>Ambiente de Produção - Versão XML: 4.00 - Versão XSLT: 2.05</strong></li></ul>`,
		n.number, n.at.Format("02/01/2006 15:04:05"), n.protocol(), n.at.Add(5*time.Second).Format("02/01/2006 15:04:05"))
	w(`<h4>Chave de acesso</h4><ul><li><strong>Chave de acesso:</strong><br><span class="chave">%s</span></li></ul>`, n.key)
	consumer := "CONSUMIDOR NÃO IDENTIFICADO"
	if n.consumer != "" {
		consumer = "CPF do Consumidor: " + n.consumer
	}
	w(`<h4>Consumidor</h4><ul><li><strong>%s</strong></li></ul></div></body></html>`, consumer)
	return []byte(b.String())
}
