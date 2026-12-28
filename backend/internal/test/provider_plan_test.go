package test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"smart-campaign-composer/internal/application/delivery"
	"smart-campaign-composer/internal/domain"
	"smart-campaign-composer/internal/infrastructure/config"
	"smart-campaign-composer/internal/infrastructure/provider"
	"smart-campaign-composer/internal/mockprovider"
	"smart-campaign-composer/internal/test/testkit"
)

// The application must see "not sent" while a plan cuts the provider off, and never "no answer".
func TestProviderPlan_UnreachableMeansNotSent(t *testing.T) {
	t.Parallel()
	addr := freeAddr(t)
	mock := mockprovider.New(config.MockProvider{
		HTTPAddr: addr, ProviderKey: config.NewSecret(testProviderKey), WebhookSecret: config.NewSecret(testWebhookSecret),
		WebhookURL: "http://" + freeAddr(t),
	}, zap.NewNop())
	go func() { _ = mock.Run(t.Context()) }()
	canConnect := func() bool {
		connection, err := net.Dial("tcp", addr)
		if err == nil {
			_ = connection.Close()
		}
		return err == nil
	}
	testkit.Eventually(t, testWait, "the provider", canConnect)
	now := time.Now()
	answer := httptest.NewRecorder()
	mock.ServeHTTP(answer, httptest.NewRequest(http.MethodPut, "/admin/plan", strings.NewReader(toJSON(t, fields{
		"id": "p", "ends_at": now.Add(time.Hour),
		"faults": []fields{{"id": "f", "kind": "unreachable", "starts_at": now, "ends_at": now.Add(2 * time.Second)}},
	}))))
	if answer.Code != http.StatusNoContent {
		t.Fatalf("%d %s", answer.Code, answer.Body)
	}
	testkit.Eventually(t, testWait, "refused connections", func() bool { return !canConnect() })

	client := provider.NewClient("http://"+addr, testProviderKey)
	message := delivery.Message{Channel: domain.SMS, Batch: domain.NewBatchID(), Text: "x", To: []delivery.Person{{Address: "+905550000001"}}}
	if got := client.Send(t.Context(), message); got.Kind != domain.Unavailable {
		t.Errorf("%+v, want %s", got, domain.Unavailable)
	}
	testkit.Eventually(t, testWait, "the provider to be back", canConnect)
	message.Batch = domain.NewBatchID()
	if got := client.Send(t.Context(), message); got.Kind != domain.Accepted {
		t.Errorf("%+v, want %s", got, domain.Accepted)
	}
}
