package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"provisions-loyalty/lib/sender"
)

func (ts *TestSuiteData) TestSimulatorReply() {
	ts.Run("a simulated message shows on the page and is delivered; a STOP typed there turns consent off", func() {
		ts.clearQueue()
		sim := sender.NewSimulator("whatsapp")
		svc := ts.newService(sim, nil, nil, nil)
		router := NewEngagementRouter(svc)
		customerID, local := ts.newCustomer(true, false)
		eventID := ts.newSaleEvent(&customerID)

		_, err := svc.RunOnce(context.Background())
		ts.Require().NoError(err)
		ts.Require().Len(sim.Messages(), 1)
		ts.Eventually(func() bool {
			status, _, _ := ts.messageFor(eventID)
			return status == "delivered"
		}, 3*time.Second, 100*time.Millisecond)

		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/dev/simulator/messages", nil))
		ts.Contains(w.Body.String(), sim.Messages()[0].ProviderMessageID)

		w = httptest.NewRecorder()
		body := `{"channel":"whatsapp","phone":"` + local + `","text":"STOP"}`
		req := httptest.NewRequest(http.MethodPost, "/dev/simulator/reply", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		ts.Equal(http.StatusOK, w.Code, w.Body.String())
		ts.Contains(w.Body.String(), "opted_out")
		ts.Equal(1, ts.countRows("SELECT COUNT(*) FROM customer_consents WHERE customer_id = $1 AND channel = 'whatsapp' AND NOT granted", customerID))
	})
}
