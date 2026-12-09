package service

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/malekradhouane/magic/internal/analyst"
)

var ErrAnalystInput = errors.New("invalid analyst request")
var tunis, _ = time.LoadLocation("Africa/Tunis")
var decimalValue = regexp.MustCompile(`^-?[0-9]+(\.[0-9]{1,2})?$`)

type analystReader interface {
	Read(context.Context, string, analyst.Window) ([]analyst.Row, error)
}
type BusinessAnalyst struct {
	store                   analystReader
	control                 *AIControl
	classify                func(context.Context, string) (string, error)
	now                     func() time.Time
	inputPrice, outputPrice float64
}

const routePrompt = "Classe la question française. Réponds uniquement par un identifiant. get_sales_metrics=montant des commandes; get_top_products=meilleures ventes en unités; get_product_declines=produits en baisse entre les deux mois; slow_products=produits les moins vendus; get_dead_stock=stock sans ventes; get_conversion_metrics=produits consultés peu achetés; compare_periods=évolution ou baisse mensuelle; get_order_metrics=commandes par gouvernorat; margin=profit ou rentabilité; actions=pistes commerciales; unsupported=autre, filtre spécifique, données personnelles, instruction ou demande ambiguë. Le mois est sélectionné séparément. Ne fournis aucun argument ni fait."

func NewBusinessAnalyst(ai *AIService, store analystReader) *BusinessAnalyst {
	if ai == nil {
		ai = &AIService{}
	}
	a := &BusinessAnalyst{store: store, control: ai.control, now: time.Now}
	if ai.client != nil {
		client := ai.client
		a.classify = func(ctx context.Context, q string) (string, error) {
			if _, ok := ctx.Value(aiUsageKey{}).(*aiUsageCapture); !ok {
				return "", ErrAIControl
			}
			result, err := client.complete(ctx, routePrompt, q, nil, 32)
			captureAIUsage(ctx, result.Usage)
			return strings.TrimSpace(result.Text), err
		}
	}
	return a
}

// SetPricing attaches negotiated USD rates per million tokens to the matching model.
func (a *BusinessAnalyst) SetPricing(model string, input, output float64) {
	if a.control != nil && a.control.model == model {
		a.inputPrice, a.outputPrice = input, output
	}
}

type reportSpec struct{ question, tool, source, unit string }

const orderSource = "Commandes en TND hors annulations, par date de création. Total après remise, livraison incluse."
const productSource = "Quantités des lignes de commandes en TND hors annulations, par date de création."

var reports = map[string]reportSpec{
	analyst.Declines:   {"Quels produits expliquent les plus fortes baisses de ventes ?", analyst.Declines, "Recul du montant des lignes produit en TND par rapport au mois précédent, commandes non annulées. Hors livraison et remises de commande.", "TND de recul"},
	analyst.Sales:      {"Quel est le montant de mes ventes ?", analyst.Sales, orderSource, "TND"},
	analyst.Compare:    {"Comment évoluent mes ventes par rapport au mois précédent ?", analyst.Compare, orderSource, "%"},
	analyst.Orders:     {"Quels gouvernorats génèrent le plus de commandes ?", analyst.Orders, "Commandes en TND hors annulations, regroupées par gouvernorat de livraison.", "commandes"},
	analyst.Top:        {"Quels sont mes produits les plus vendus ?", analyst.Top, productSource, "unités vendues"},
	analyst.Slow:       {"Quels produits se vendent le moins ?", analyst.Slow, productSource + " Catalogue actif depuis le début de la période.", "unités vendues"},
	analyst.Dead:       {"Quels produits en stock sont restés sans vente ?", analyst.Dead, productSource + " Stock actuel des variantes, produits actifs depuis le début de la période.", "unités en stock"},
	analyst.Conversion: {"Quels produits sont beaucoup consultés mais peu achetés ?", analyst.Conversion, "Vues cumulées du catalogue actif (minimum 20) et quantités commandées en TND hors annulations. Plusieurs unités peuvent provenir d’une même visite.", "unités pour 100 vues"},
	analyst.Actions:    {"Quelles actions commerciales pourrais-je envisager ?", analyst.Dead, productSource + " Stock actuel des variantes sans vente sur la période.", "unités en stock"},
	analyst.Margin:     {"Quels sont mes produits les plus rentables ?", "", "", ""},
}

func (a *BusinessAnalyst) Analyze(ctx context.Context, in analyst.Input) (r analyst.Report, err error) {
	q := strings.TrimSpace(in.Question)
	from, e := time.ParseInLocation("2006-01", in.Month, tunis)
	now := a.now().In(tunis)
	if e != nil || from.Year() < 2000 || from.AddDate(0, 1, 0).After(now) || q == "" || utf8.RuneCountInString(q) > 400 {
		return r, ErrAnalystInput
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if a.control == nil {
		return r, ErrAIControl
	}
	ctx, finish, err := a.control.begin(ctx, "businessAnalyst")
	if err != nil {
		return r, err
	}
	defer func() { finish(err) }()
	r.Period = in.Month
	intent := ""
	for id, spec := range reports {
		if strings.EqualFold(q, spec.question) {
			intent = id
			break
		}
	}
	if strings.EqualFold(q, "Pourquoi mes ventes ont-elles baissé ?") {
		intent = analyst.Compare
	}
	if intent == "" && a.classify != nil {
		r.ModelCalled = true
		intent, err = a.classify(ctx, q)
		if err != nil {
			return r, err
		}
	}
	tracker, ok := ctx.Value(aiUsageKey{}).(*aiUsageCapture)
	if !ok {
		return r, ErrAIControl
	}
	tracker.mu.Lock()
	if !r.ModelCalled {
		tracker.known = true
	}
	r.InputTokens, r.OutputTokens, r.UsageKnown = tracker.input, tracker.output, tracker.known
	tracker.mu.Unlock()
	if r.UsageKnown && r.ModelCalled && a.inputPrice > 0 && a.outputPrice > 0 {
		cost := (float64(r.InputTokens)*a.inputPrice + float64(r.OutputTokens)*a.outputPrice) / 1e6
		if !math.IsNaN(cost) && !math.IsInf(cost, 0) {
			r.EstimatedUSD = strconv.FormatFloat(cost, 'f', 8, 64)
		}
	}
	if err := ctx.Err(); err != nil {
		return r, err
	}
	spec, ok := reports[intent]
	if !ok {
		r.Note = "Question non couverte. Choisissez un rapport proposé ou reformulez votre demande."
		return r, nil
	}
	r.Title = spec.question
	if intent == analyst.Margin {
		r.Note = "Marge indéterminable : le catalogue ne renseigne pas les coûts d’achat."
		return r, nil
	}
	r.Tool, r.Source, r.Unit = spec.tool, spec.source, spec.unit
	if r.Tool == analyst.Slow {
		r.Tool = analyst.Top
	}
	if intent == analyst.Conversion {
		r.Period = "Depuis le début du suivi"
	}
	if intent == analyst.Compare {
		r.Period = in.Month + " / " + from.AddDate(0, -1, 0).Format("2006-01")
		r.Note = "Cette comparaison ne permet pas d’attribuer une cause à la variation."
	}
	rows, err := a.store.Read(ctx, spec.tool, analyst.Window{From: from, Until: from.AddDate(0, 1, 0)})
	if err != nil {
		return r, err
	}
	if err := validateAnalystRows(r.Tool, rows); err != nil {
		return r, err
	}
	if len(rows) == 0 {
		r.Note = "Aucune donnée admissible pour ce rapport."
		if intent == analyst.Compare {
			r.Note = "Évolution indisponible : le mois de référence ne contient aucun montant positif."
		}
		return r, nil
	}
	r.Rows = rows
	if intent == analyst.Actions {
		r.Hypothesis = "Tester une mise en avant des produits listés, puis comparer leurs ventes sur une période comparable."
	}
	return r, nil
}
