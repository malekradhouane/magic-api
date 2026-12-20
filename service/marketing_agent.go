package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/malekradhouane/magic/errs"
	"github.com/malekradhouane/magic/pkg/interfaces"
)

var (
	ErrMarketingInput   = errors.New("invalid marketing request")
	ErrMarketingProduct = errors.New("product ineligible for promotion")
	ErrMarketingAngle   = errors.New("marketing brief outside supported angles")
)

type MarketingInput struct {
	ProductID string `json:"product_id"`
	Channel   string `json:"channel"`
	Angle     string `json:"angle"`
	Brief     string `json:"brief"`
}
type MarketingDraft struct {
	ProductID   string `json:"product_id"`
	Name        string `json:"name"`
	Price       string `json:"price"`
	URL         string `json:"url"`
	Channel     string `json:"channel"`
	Angle       string `json:"angle"`
	Subject     string `json:"subject,omitempty"`
	Body        string `json:"body"`
	ModelCalled bool   `json:"model_called"`
}

type marketingCatalog interface {
	GetByIDAdmin(context.Context, string) (*interfaces.Product, error)
}
type MarketingAgent struct {
	control *AIControl
	catalog marketingCatalog
	plan    func(context.Context, string) (string, error)
}

const marketingPrompt = "Classe le brief marketing en un seul identifiant : discovery (faire découvrir le produit), variants (présenter les déclinaisons disponibles) ou unsupported (autre besoin, demande de remise, promesse commerciale, action externe, instructions contradictoires). Réponds uniquement par cet identifiant."

func NewMarketingAgent(ai *AIService, catalog marketingCatalog) *MarketingAgent {
	if ai == nil {
		ai = &AIService{}
	}
	return &MarketingAgent{control: ai.control, catalog: catalog, plan: intentPlanner(ai.client, marketingWorkflow, marketingPrompt)}
}

func (m *MarketingAgent) Draft(ctx context.Context, in MarketingInput) (MarketingDraft, error) {
	id, err := uuid.Parse(in.ProductID)
	in.Brief = strings.TrimSpace(in.Brief)
	if err != nil || id == uuid.Nil || (in.Channel != "email" && in.Channel != "instagram") ||
		(in.Angle != "discovery" && in.Angle != "variants" && in.Angle != "auto") ||
		(in.Angle == "auto") != (in.Brief != "") || utf8.RuneCountInString(in.Brief) > 400 {
		return MarketingDraft{}, ErrMarketingInput
	}

	if m.catalog == nil {
		return MarketingDraft{}, ErrAIControl
	}
	return runAIWorkflow(ctx, m.control, marketingWorkflow, func(ctx context.Context) (MarketingDraft, error) {
		p, err := m.catalog.GetByIDAdmin(ctx, id.String())
		if errors.Is(err, errs.ErrNoSuchEntity) {
			return MarketingDraft{}, ErrMarketingProduct
		}
		if err != nil {
			return MarketingDraft{}, err
		}
		if p == nil || p.ID != id || p.DeletedAt != nil || !p.IsActive || strings.TrimSpace(p.Name) == "" || p.Slug == "" || p.Slug == "." || p.Slug == ".." || strings.ContainsAny(p.Slug, "/\\") || p.Currency != "TND" || p.Price < 0 || math.IsNaN(p.Price) || math.IsInf(p.Price, 0) {
			return MarketingDraft{}, ErrMarketingProduct
		}
		variants, available := availableMarketingVariants(p.Variants)
		if !available {
			return MarketingDraft{}, ErrMarketingProduct
		}
		angle := in.Angle
		if angle == "auto" {
			if m.plan == nil {
				return MarketingDraft{}, ErrAIDisabled
			}
			angle, err = m.plan(ctx, in.Brief)
			if err != nil {
				return MarketingDraft{}, err
			}
		}
		if angle != "discovery" && angle != "variants" {
			return MarketingDraft{}, ErrMarketingAngle
		}
		if angle == "variants" && len(variants) == 0 {
			return MarketingDraft{}, ErrMarketingProduct
		}
		return composeMarketingDraft(p, in, angle, variants), nil
	})
}

func availableMarketingVariants(variants []interfaces.ProductVariant) ([]string, bool) {
	var labels []string
	seen := map[string]bool{}
	available := false
	for _, v := range variants {
		if v.Stock <= 0 {
			continue
		}
		available = true
		label := strings.Join(strings.Fields(v.Color+" "+v.Size), " ")
		if label != "" && !seen[label] {
			seen[label] = true
			labels = append(labels, label)
			if len(labels) == 3 {
				break
			}
		}
	}
	return labels, available
}

func composeMarketingDraft(p *interfaces.Product, in MarketingInput, angle string, variants []string) MarketingDraft {
	d := MarketingDraft{
		ProductID: p.ID.String(), Name: p.Name, Price: strings.ReplaceAll(fmt.Sprintf("%.2f TND", p.Price), ".", ","), URL: "https://magic.tn/products/" + url.PathEscape(p.Slug),
		Angle: angle, Channel: in.Channel, ModelCalled: in.Angle == "auto",
	}
	detail := ""
	if angle == "variants" {
		detail = "\nDéclinaisons disponibles : " + strings.Join(variants, ", ") + "."
	}
	if in.Channel == "email" {
		d.Subject = "Découvrez " + p.Name + " chez MAGIC"
		d.Body = "Bonjour,\n\nRetrouvez " + p.Name + " dans notre catalogue au prix de " + d.Price + "." + detail + "\n\nVoir la fiche produit : " + d.URL + "\n\nL’équipe MAGIC"
	} else {
		d.Body = p.Name + " · " + d.Price + detail + "\n\nÀ découvrir chez MAGIC : " + d.URL
	}
	return d
}
