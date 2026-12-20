package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/malekradhouane/magic/internal/analyst"
	"github.com/malekradhouane/magic/pkg/interfaces"
	"github.com/malekradhouane/magic/service"
	"github.com/malekradhouane/magic/store/postgres"
	"github.com/stretchr/testify/require"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type analystTestSettings struct{}

func (analystTestSettings) GetByKey(context.Context, string) (*interfaces.Setting, error) {
	return &interfaces.Setting{Value: interfaces.SettingsValue{"requests_per_minute": 1}}, nil
}

type integrationMarketingCatalog struct{ reads int }

func (s *integrationMarketingCatalog) GetByIDAdmin(_ context.Context, id string) (*interfaces.Product, error) {
	s.reads++
	productID, err := uuid.Parse(id)
	if err != nil {
		return nil, err
	}
	return &interfaces.Product{ID: productID, Name: "Robe", Slug: "robe", IsActive: true, Currency: "TND", Price: 75, Variants: []interfaces.ProductVariant{{Stock: 2, Size: "M"}}}, nil
}

func TestBusinessAnalystAPIWithPostgres(t *testing.T) {
	dsn := os.Getenv("MAGIC_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("requires migrated CI PostgreSQL")
	}
	db, err := gorm.Open(pg.Open(dsn))
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"get_sales_metrics"}}],"usage":{"prompt_tokens":12,"completion_tokens":3}}`))
	}))
	t.Cleanup(provider.Close)
	err = db.Connection(func(conn *gorm.DB) error {
		for _, sql := range []string{"CREATE TEMP TABLE orders (LIKE public.orders INCLUDING DEFAULTS)", "CREATE TEMP TABLE ai_usage (LIKE public.ai_usage INCLUDING ALL)",
			`INSERT INTO orders (order_number,created_at,status,subtotal,total_price,shipping_info) VALUES ('TEST','2024-03-15','confirmed',12.30,12.30,'{}')`} {
			if err := conn.Exec(sql).Error; err != nil {
				return err
			}
		}
		ai := service.NewAIService(service.ProviderConfig{APIKey: "test", Model: "fixture", BaseURL: provider.URL})
		ai.SetControl(service.NewAIControl(analystTestSettings{}, postgres.NewAIUsageStore(conn), "fixture"))
		r := gin.New()
		actor := "fixture-admin"
		auth := func(c *gin.Context) { c.Set("JWT_PAYLOAD", jwt.MapClaims{"role": "admin", "id": actor}) }
		SetupBusinessAnalyst(r.Group("/api"), auth, service.NewBusinessAnalyst(ai, postgres.NewAnalystStore(conn)))
		catalog := new(integrationMarketingCatalog)
		SetupMarketingAgent(r.Group("/api"), auth, service.NewMarketingAgent(ai, catalog))
		ask := func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("POST", "/api/admin/ai/business-analyst", strings.NewReader(`{"question":"Montant commandé ?","month":"2024-03"}`)))
			return w
		}
		w := ask()
		require.Equal(t, 200, w.Code, w.Body.String())
		var response struct {
			Result analyst.Report `json:"result"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		require.Len(t, response.Result.Rows, 1)
		require.Equal(t, "12.30", response.Result.Rows[0].Value)
		require.True(t, response.Result.ModelCalled)
		require.Equal(t, 12, response.Result.InputTokens)
		require.Equal(t, 429, ask().Code)
		marketingRequest := func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("POST", "/api/admin/ai/marketing-draft", strings.NewReader(`{"product_id":"b4cb48b8-126d-42ad-a539-f0769ab2611b","channel":"email","angle":"discovery"}`)))
			return w
		}
		require.Equal(t, 429, marketingRequest().Code)
		require.Zero(t, catalog.reads)
		summary, err := ai.Control().Summary(context.Background())
		require.NoError(t, err)
		flows := summary["flows"].([]interfaces.AIFlowUsage)
		require.Len(t, flows, 1)
		require.Equal(t, "businessAnalyst", flows[0].Flow)
		require.Equal(t, int64(12), flows[0].InputTokens)
		require.Equal(t, flows[0].AIUsageSummary, summary["month"])
		var usage interfaces.AIUsage
		require.NoError(t, conn.WithContext(context.Background()).First(&usage).Error)
		require.Equal(t, "succeeded", usage.Status)
		require.Equal(t, "businessAnalyst", usage.Flow)
		require.Equal(t, 3, usage.OutputTokens)
		actor = "second-admin"
		marketing := marketingRequest()
		require.Equal(t, 200, marketing.Code, marketing.Body.String())
		require.Contains(t, marketing.Body.String(), "75,00 TND")
		require.Equal(t, 1, catalog.reads)
		summary, err = ai.Control().Summary(context.Background())
		require.NoError(t, err)
		require.Equal(t, int64(2), summary["month"].(interfaces.AIUsageSummary).Requests)
		flows = summary["flows"].([]interfaces.AIFlowUsage)
		require.Len(t, flows, 2)
		require.Equal(t, "marketingDraft", flows[1].Flow)
		require.Equal(t, int64(1), flows[1].KnownUsage)
		require.Zero(t, flows[1].InputTokens)
		return nil
	})
	require.NoError(t, err)
}
