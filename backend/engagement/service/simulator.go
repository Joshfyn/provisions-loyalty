package service

import (
	"context"
	_ "embed"
	"net/http"
	"sort"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"

	"provisions-loyalty/engagement/dto"
	"provisions-loyalty/engagement/middleware"
	"provisions-loyalty/engagement/model"
	"provisions-loyalty/lib/sender"
)

//go:embed simulator.html
var simulatorPage []byte

// simulatedDelivery is how long after sending the simulator reports a message delivered, like a phone would.
const simulatedDelivery = time.Second

// simulators returns the WhatsApp and SMS senders that are simulators.
func (svc *EngagementService) simulators() []*sender.Simulator {
	var sims []*sender.Simulator
	for _, s := range []sender.ISender{svc.WhatsApp, svc.SMS} {
		if sim, ok := s.(*sender.Simulator); ok {
			sims = append(sims, sim)
		}
	}
	return sims
}

// wireSimulators marks each simulated message delivered shortly after it is sent, through the same
// status update a provider's delivery report uses.
func (svc *EngagementService) wireSimulators() {
	for _, sim := range svc.simulators() {
		sim.OnSent = func(providerMessageID string) {
			time.AfterFunc(simulatedDelivery, func() {
				_, err := model.ApplyDeliveryStatus(context.Background(), svc.DB, sender.ProviderSimulator, providerMessageID, model.DeliveryDelivered)
				if err != nil {
					svc.Logger.Errorf(nil, "wireSimulators failed to mark a message delivered: %v", err)
				}
			})
		}
	}
}

// SimulatorPage serves the local inbox page.
func (svc *EngagementService) SimulatorPage(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", simulatorPage)
}

// SimulatorMessages lists what the simulators sent, oldest first.
func (svc *EngagementService) SimulatorMessages(c *gin.Context) {
	var all []sender.SimulatedMessage
	for _, sim := range svc.simulators() {
		all = append(all, sim.Messages()...)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].SentAt.Before(all[j].SentAt) })
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"messages": all})
}

// SimulatorReply handles a reply typed on the page exactly like a reply from the provider: STOP, START or a name.
func (svc *EngagementService) SimulatorReply(c *gin.Context) {
	req := c.MustGet(middleware.ReqBodySimReply).(dto.SimulatorReplyRequest)

	action, ok := svc.processReply(c, req.Channel, "sim-in."+uuid.Must(uuid.NewV4()).String(), req.Phone, req.Text)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"action": action})
}
