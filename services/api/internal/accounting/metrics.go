package accounting

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"notax/api/internal/authorization"
	"notax/api/internal/core/apperr"
	"notax/api/internal/core/decimal"
	"notax/api/internal/infrastructure/ratelimit"
	"notax/api/internal/settings"
)

var ruleMetrics = ratelimit.Rule{Name: "metrics", Limit: 240, Window: time.Minute, Setting: settings.LimitSearches}

const (
	metricsTimeout = 10 * time.Second
	metricsIssuers = 100
	maxDays        = 366
	maxWeekDays    = 5 * maxDays

	byDay   = "day"
	byWeek  = "week" // de segunda a domingo
	byMonth = "month"
	byYear  = "year"
)

// MetricsFilter restringe as métricas. Sem datas, vale tudo o que o workspace tem.
type MetricsFilter struct {
	From, To string // AAAA-MM-DD, inclusive
	By       string // vazio: escolhido pelo tamanho do intervalo
	Issuer   string
	Model    string
}

type Metrics struct {
	From string `json:"from"`
	To   string `json:"to"`
	By   string `json:"by"`
	MetricsTotals
	AverageAmount     *decimal.Decimal `json:"averageAmount"`
	WithoutTotalCount int              `json:"withoutTotalCount"`
	CancelledCount    int              `json:"cancelledCount"`
	// Notas sem o dia da emissão: contam no mês delas, mas não aparecem na série por dia.
	WithoutDateCount  int              `json:"withoutDateCount"`
	WithoutDateAmount decimal.Decimal  `json:"withoutDateAmount"`
	Previous          *MetricsPrevious `json:"previous"`
	Series            []MetricsPoint   `json:"series"`
	// Os sete dias da semana e as 24 horas, inclusive os sem notas.
	Weekdays []MetricsWeekday `json:"weekdays"`
	Hours    []MetricsHour    `json:"hours"`
	// Notas sem a hora da emissão: ficam fora de Hours.
	WithoutTimeCount int              `json:"withoutTimeCount"`
	Issuers          []Issuer         `json:"issuers"`
	IssuerCount      int              `json:"issuerCount"`
	Payments         []MetricsPayment `json:"payments"`
}

type MetricsTotals struct {
	DocumentCount int             `json:"documentCount"`
	TotalAmount   decimal.Decimal `json:"totalAmount"`
}

// MetricsPrevious é o intervalo anterior de mesmo tamanho. No mês ou ano em
// andamento, ele também para no dia de hoje, para a comparação ser justa.
type MetricsPrevious struct {
	From string `json:"from"`
	To   string `json:"to"`
	MetricsTotals
}

type MetricsPoint struct {
	Start string `json:"start"`
	MetricsTotals
}

type MetricsWeekday struct {
	Weekday int `json:"weekday"` // 1 é segunda, 7 é domingo
	MetricsTotals
}

type MetricsHour struct {
	Hour int `json:"hour"`
	MetricsTotals
}

type MetricsPayment struct {
	Method *string `json:"method"` // nulo quando a nota não informa
	MetricsTotals
}

type MetricsOptions struct {
	Competences []string       `json:"competences"`
	Issuers     []IssuerOption `json:"issuers"`
	Models      []string       `json:"models"`
}

type IssuerOption struct {
	TaxID string  `json:"taxId"`
	Name  *string `json:"name"`
}

// A competência restringe pelo índice. Uma nota sem dia só entra se o mês inteiro estiver no intervalo.
const metricsWhere = `
	WHERE d.workspace_id = $1 AND d.competence BETWEEN left($2::text, 7) AND left($3::text, 7)
	  AND CASE WHEN d.issue_date IS NOT NULL THEN d.issue_date BETWEEN $2::text::date AND $3::text::date
	      ELSE (d.competence || '-01')::date >= $2::text::date
	       AND ((d.competence || '-01')::date + interval '1 month - 1 day')::date <= $3::text::date END
	  AND ($4::text = '' OR d.issuer_tax_id = $4) AND ($5::text = '' OR d.model = $5) `

const (
	valued    = `d.fiscal_status <> 'cancelled'`
	sumValued = `COALESCE(sum(d.total_amount) FILTER (WHERE ` + valued + `), 0.00)::text`
	// O nome mais recente que o emitente declarou.
	issuerNames = `(array_agg(COALESCE(p.trade_name, p.name) ORDER BY d.id DESC) FILTER (WHERE COALESCE(p.trade_name, p.name) IS NOT NULL))[1]`
	withIssuer  = ` FROM fiscal_documents d LEFT JOIN fiscal_parties p ON p.document_id = d.id AND p.role = 'issuer' `
)

func (s *Service) metricsAllowed(ctx context.Context, a Actor) error {
	if err := s.require(ctx, a, authorization.AccountingRead); err != nil {
		return err
	}
	return s.limiter.Allow(ctx, ruleMetrics, a.UserID.String())
}

func (s *Service) Metrics(ctx context.Context, a Actor, f MetricsFilter) (Metrics, error) {
	if err := s.metricsAllowed(ctx, a); err != nil {
		return Metrics{}, err
	}
	today := time.Now().In(manaus)
	r, err := parseRange(f, today)
	if err != nil {
		return Metrics{}, err
	}
	// Somar anos de notas é pesado: poucas consultas de cada vez, e nenhuma sem fim.
	limited, cancel := context.WithTimeout(ctx, metricsTimeout)
	defer cancel()
	var out Metrics
	leave, err := s.metrics.Enter(limited, a.UserID.String())
	if err == nil {
		defer leave()
		err = pgx.BeginTxFunc(limited, s.pool, consistent, func(tx pgx.Tx) error {
			out, err = readMetrics(limited, tx, a, f, r, today)
			return err
		})
	}
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		err = apperr.New(apperr.KindUnprocessable, "METRICS_TIMEOUT", "O cálculo demorou demais. Escolha um intervalo menor.")
	}
	return out, err
}

// interval é um trecho de dias, com as duas pontas incluídas.
type interval struct{ from, to time.Time }

func (r interval) days() int { return int(r.to.Sub(r.from).Hours()/24) + 1 }
func (r interval) months() int {
	return (r.to.Year()-r.from.Year())*12 + int(r.to.Month()-r.from.Month()) + 1
}

func day(t time.Time) string { return t.Format(time.DateOnly) }

// parseRange devolve nulo quando o pedido é por todo o histórico.
func parseRange(f MetricsFilter, today time.Time) (*interval, error) {
	fields := map[string]string{}
	if !slices.Contains([]string{"", byDay, byWeek, byMonth, byYear}, f.By) {
		fields["by"] = "Use day, week, month ou year."
	}
	if !slices.Contains([]string{"", "55", "65", "nfse"}, f.Model) {
		fields["model"] = "Use 55, 65 ou nfse."
	}
	if len(f.Issuer) > 14 {
		fields["issuer"] = "Informe um CNPJ ou CPF sem pontuação."
	}
	var r *interval
	if f.From != "" || f.To != "" {
		read := func(name, value string) time.Time {
			t, err := time.Parse(time.DateOnly, value)
			if err != nil || t.Year() < 2006 || t.Year() > today.Year()+1 {
				fields[name] = "Informe uma data válida."
			}
			return t
		}
		r = &interval{read("from", f.From), read("to", f.To)}
		if len(fields) == 0 && r.to.Before(r.from) {
			fields["to"] = "A data final vem antes da inicial."
		}
	}
	if len(fields) == 0 && r != nil && f.By == byDay && r.days() > maxDays {
		fields["by"] = "Por dia, o intervalo máximo é de um ano."
	}
	if len(fields) == 0 && r != nil && f.By == byWeek && r.days() > maxWeekDays {
		fields["by"] = "Por semana, o intervalo máximo é de cinco anos."
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}
	return r, nil
}

// previous recua o mesmo número de meses, se o intervalo é de meses inteiros, ou de dias.
func (r interval) previous(today time.Time) interval {
	if r.from.Day() != 1 || r.to.AddDate(0, 0, 1).Day() != 1 {
		return interval{r.from.AddDate(0, 0, -r.days()), r.from.AddDate(0, 0, -1)}
	}
	p := interval{r.from.AddDate(0, -r.months(), 0), r.from.AddDate(0, 0, -1)}
	now := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	if now.Before(r.from) || !now.Before(r.to) {
		return p
	}
	// O mesmo dia do mês, ou o último, quando o mês é mais curto.
	month := time.Date(now.Year(), now.Month()-time.Month(r.months()), 1, 0, 0, 0, 0, time.UTC)
	last := month.AddDate(0, 1, -1)
	if p.to = month.AddDate(0, 0, now.Day()-1); p.to.After(last) {
		p.to = last
	}
	return p
}

func (r interval) grouping() string {
	switch {
	case r.days() <= 62:
		return byDay
	case r.months() <= 36:
		return byMonth
	}
	return byYear
}

func readMetrics(ctx context.Context, tx pgx.Tx, a Actor, f MetricsFilter, asked *interval, today time.Time) (Metrics, error) {
	r := interval{}
	if asked != nil {
		r = *asked
	} else {
		now := today.Format("2006-01")
		var first, last string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(min(competence), $2), COALESCE(max(competence), $2) FROM fiscal_documents WHERE workspace_id = $1`,
			a.WorkspaceID, now).Scan(&first, &last); err != nil {
			return Metrics{}, err
		}
		r.from, _ = time.Parse("2006-01", first)
		r.to, _ = time.Parse("2006-01", last)
		r.to = r.to.AddDate(0, 1, -1)
	}
	out := Metrics{From: day(r.from), To: day(r.to), By: f.By}
	if out.By == "" || (out.By == byDay && r.days() > maxDays) || (out.By == byWeek && r.days() > maxWeekDays) {
		out.By = r.grouping()
	}
	args := func(r interval) []any { return []any{a.WorkspaceID, day(r.from), day(r.to), f.Issuer, f.Model} }

	if err := tx.QueryRow(ctx, `SELECT count(*), `+sumValued+`, round(avg(d.total_amount) FILTER (WHERE `+valued+`), 2)::text,
			count(*) FILTER (WHERE d.total_amount IS NULL AND `+valued+`), count(*) FILTER (WHERE NOT `+valued+`),
			count(*) FILTER (WHERE d.issue_date IS NULL),
			COALESCE(sum(d.total_amount) FILTER (WHERE d.issue_date IS NULL AND `+valued+`), 0.00)::text
			FROM fiscal_documents d`+metricsWhere, args(r)...).
		Scan(&out.DocumentCount, &out.TotalAmount, &out.AverageAmount, &out.WithoutTotalCount, &out.CancelledCount, &out.WithoutDateCount, &out.WithoutDateAmount); err != nil {
		return out, err
	}
	if asked != nil {
		before := r.previous(today)
		p := MetricsPrevious{From: day(before.from), To: day(before.to)}
		if err := tx.QueryRow(ctx, `SELECT count(*), `+sumValued+` FROM fiscal_documents d`+metricsWhere, args(before)...).Scan(&p.DocumentCount, &p.TotalAmount); err != nil {
			return out, err
		}
		out.Previous = &p
	}

	bucket := map[string]string{byDay: `d.issue_date::text`, byWeek: `date_trunc('week', d.issue_date)::date::text`, byMonth: `d.competence || '-01'`, byYear: `left(d.competence, 4) || '-01-01'`}[out.By]
	points, err := collect[MetricsPoint](ctx, tx, `SELECT `+bucket+`, count(*), `+sumValued+` FROM fiscal_documents d`+metricsWhere+`AND `+bucket+` IS NOT NULL GROUP BY 1 ORDER BY 1`, args(r)...)
	if err != nil {
		return out, err
	}
	out.Series = fill(points, r, out.By)

	weekdays, err := collect[MetricsWeekday](ctx, tx, `SELECT extract(isodow FROM d.issue_date)::int, count(*), `+sumValued+` FROM fiscal_documents d`+metricsWhere+`AND d.issue_date IS NOT NULL GROUP BY 1`, args(r)...)
	if err != nil {
		return out, err
	}
	for i := range 7 {
		out.Weekdays = append(out.Weekdays, MetricsWeekday{Weekday: i + 1, MetricsTotals: MetricsTotals{TotalAmount: "0.00"}})
	}
	for _, w := range weekdays {
		out.Weekdays[w.Weekday-1] = w
	}
	// Sem hora, a linha vem como -1.
	hours, err := collect[MetricsHour](ctx, tx, `SELECT COALESCE(extract(hour FROM d.issue_time)::int, -1), count(*), `+sumValued+` FROM fiscal_documents d`+metricsWhere+`GROUP BY 1`, args(r)...)
	if err != nil {
		return out, err
	}
	for i := range 24 {
		out.Hours = append(out.Hours, MetricsHour{Hour: i, MetricsTotals: MetricsTotals{TotalAmount: "0.00"}})
	}
	for _, h := range hours {
		if h.Hour < 0 {
			out.WithoutTimeCount = h.DocumentCount
		} else {
			out.Hours[h.Hour] = h
		}
	}

	type issuerRow struct {
		Issuer
		Count int
	}
	issuers, err := collect[issuerRow](ctx, tx, `SELECT d.issuer_tax_id, `+issuerNames+`, count(*), `+sumValued+`, count(*) OVER ()`+withIssuer+metricsWhere+`
		GROUP BY 1 ORDER BY COALESCE(sum(d.total_amount) FILTER (WHERE `+valued+`), 0) DESC, count(*) DESC, 1 LIMIT $6`, append(args(r), metricsIssuers)...)
	if err != nil {
		return out, err
	}
	out.Issuers = make([]Issuer, len(issuers))
	for i, row := range issuers {
		out.Issuers[i], out.IssuerCount = row.Issuer, row.Count
	}

	// O valor pago em dinheiro inclui o troco, que volta para quem comprou.
	out.Payments, err = collect[MetricsPayment](ctx, tx, `
		WITH n AS MATERIALIZED (SELECT d.id, d.total_amount, COALESCE(d.change_amount, 0) AS change FROM fiscal_documents d`+metricsWhere+`
			AND `+valued+` AND d.total_amount IS NOT NULL),
		paid AS (SELECT n.id, p.method_code AS method, sum(p.amount) - CASE WHEN p.method_code = '01' THEN n.change ELSE 0 END AS amount
			FROM n JOIN fiscal_payments p ON p.workspace_id = $1 AND p.document_id = n.id GROUP BY n.id, n.change, p.method_code)
		SELECT method, count(*), sum(amount)::text FROM (
			SELECT method, amount FROM paid WHERE amount > 0
			UNION ALL SELECT NULL, n.total_amount FROM n WHERE NOT EXISTS (SELECT 1 FROM paid WHERE paid.id = n.id)) x
		GROUP BY method ORDER BY sum(amount) DESC, method`, args(r)...)
	return out, err
}

// fill inclui os dias, semanas, meses ou anos sem notas.
func fill(points []MetricsPoint, r interval, by string) []MetricsPoint {
	start, step := r.from, [3]int{0, 0, 1}
	switch by {
	case byWeek:
		start, step = r.from.AddDate(0, 0, -(int(r.from.Weekday())+6)%7), [3]int{0, 0, 7}
	case byMonth:
		start, step = time.Date(r.from.Year(), r.from.Month(), 1, 0, 0, 0, 0, time.UTC), [3]int{0, 1, 0}
	case byYear:
		start, step = time.Date(r.from.Year(), 1, 1, 0, 0, 0, 0, time.UTC), [3]int{1, 0, 0}
	}
	known := make(map[string]MetricsPoint, len(points))
	for _, p := range points {
		known[p.Start] = p
	}
	out := []MetricsPoint{}
	for t := start; !t.After(r.to); t = t.AddDate(step[0], step[1], step[2]) {
		p, ok := known[day(t)]
		if !ok {
			p = MetricsPoint{Start: day(t), MetricsTotals: MetricsTotals{TotalAmount: "0.00"}}
		}
		out = append(out, p)
	}
	return out
}

func collect[T any](ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if out == nil {
		out = []T{}
	}
	return out, err
}

// MetricsOptions lista os meses, emitentes e modelos que têm notas, para os filtros.
func (s *Service) MetricsOptions(ctx context.Context, a Actor) (MetricsOptions, error) {
	out := MetricsOptions{Competences: []string{}, Models: []string{}}
	if err := s.metricsAllowed(ctx, a); err != nil {
		return out, err
	}
	err := pgx.BeginTxFunc(ctx, s.pool, consistent, func(tx pgx.Tx) (err error) {
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(array_agg(DISTINCT competence ORDER BY competence DESC), '{}'), COALESCE(array_agg(DISTINCT model ORDER BY model), '{}')
			FROM fiscal_documents WHERE workspace_id = $1`, a.WorkspaceID).Scan(&out.Competences, &out.Models); err != nil {
			return err
		}
		out.Issuers, err = collect[IssuerOption](ctx, tx, `SELECT d.issuer_tax_id, `+issuerNames+withIssuer+`
			WHERE d.workspace_id = $1 AND d.issuer_tax_id IS NOT NULL GROUP BY 1 ORDER BY 2 NULLS LAST, 1 LIMIT 1000`, a.WorkspaceID)
		return err
	})
	return out, err
}
