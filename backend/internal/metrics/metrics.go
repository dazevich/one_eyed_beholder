package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Recorder tracks domain-level operational metrics for the tavern cashier.
// Replayed responses increment ONLY the replay counter (FR-015).
type Recorder struct {
	registry *prometheus.Registry

	PaymentsTotal            prometheus.Counter
	BusinessRejectionsTotal  *prometheus.CounterVec
	IdempotencyReplaysTotal  *prometheus.CounterVec
	LootCreditsTotal          prometheus.Counter
	IdempotencyConflictsTotal prometheus.Counter
	RestocksTotal             prometheus.Counter
	RestockedItemsTotal       prometheus.Counter
}

func NewRecorder() *Recorder {
	reg := prometheus.NewRegistry()

	r := &Recorder{
		registry: reg,
		PaymentsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tavern_payments_total",
			Help: "Total number of newly paid purchase orders (excludes replays).",
		}),
		BusinessRejectionsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "tavern_business_rejections_total",
			Help: "Total number of newly rejected purchase orders by business error code (excludes replays).",
		}, []string{"code"}),
		IdempotencyReplaysTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "tavern_idempotency_replays_total",
			Help: "Total number of exact idempotency replays returned from stored records.",
		}, []string{"operation"}),
		LootCreditsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tavern_loot_credits_total",
			Help: "Total number of newly credited loot operations (excludes replays).",
		}),
		IdempotencyConflictsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tavern_idempotency_conflicts_total",
			Help: "Total number of idempotency key conflicts (409 idempotency_conflict).",
		}),
		RestocksTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tavern_restocks_total",
			Help: "Total number of warehouse restock cycles that added at least one item.",
		}),
		RestockedItemsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "tavern_restocked_items_total",
			Help: "Total number of item units added by warehouse restocks.",
		}),
	}

	reg.MustRegister(
		r.PaymentsTotal,
		r.BusinessRejectionsTotal,
		r.IdempotencyReplaysTotal,
		r.LootCreditsTotal,
		r.IdempotencyConflictsTotal,
		r.RestocksTotal,
		r.RestockedItemsTotal,
	)

	// Pre-initialize known label sets to 0 so dashboards never show "No data".
	r.BusinessRejectionsTotal.WithLabelValues("out_of_stock")
	r.BusinessRejectionsTotal.WithLabelValues("cannot_read_magic")
	r.BusinessRejectionsTotal.WithLabelValues("not_enough_gold")
	r.IdempotencyReplaysTotal.WithLabelValues("order")
	r.IdempotencyReplaysTotal.WithLabelValues("loot")

	return r
}

func (r *Recorder) Handler() http.Handler {
	return promhttp.HandlerFor(r.registry, promhttp.HandlerOpts{})
}

func (r *Recorder) IncPayment() {
	if r == nil {
		return
	}
	r.PaymentsTotal.Inc()
}

func (r *Recorder) IncBusinessRejection(code string) {
	if r == nil {
		return
	}
	r.BusinessRejectionsTotal.WithLabelValues(code).Inc()
}

func (r *Recorder) IncReplay(operation string) {
	if r == nil {
		return
	}
	r.IdempotencyReplaysTotal.WithLabelValues(operation).Inc()
}

func (r *Recorder) IncLootCredit() {
	if r == nil {
		return
	}
	r.LootCreditsTotal.Inc()
}

func (r *Recorder) IncConflict() {
	if r == nil {
		return
	}
	r.IdempotencyConflictsTotal.Inc()
}

func (r *Recorder) IncRestock(units int) {
	if r == nil {
		return
	}
	r.RestocksTotal.Inc()
	if units > 0 {
		r.RestockedItemsTotal.Add(float64(units))
	}
}
