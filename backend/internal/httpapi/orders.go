package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/azevich/one_eyed_beholder/backend/internal/orders"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

type orderRequestDTO struct {
	IdempotencyKey strictNonEmptyString `json:"idempotency_key"`
	AdventurerID   strictNonEmptyString `json:"adventurer_id"`
	ItemID         strictNonEmptyString `json:"item_id"`
	Quantity       strictPositiveInt    `json:"quantity"`
}

func (s *Server) handlePurchaseItem(w http.ResponseWriter, r *http.Request) {
	var req orderRequestDTO
	if err := decodeStrictJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if !req.IdempotencyKey.Set || !req.AdventurerID.Set || !req.ItemID.Set || !req.Quantity.Set {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	params := store.OrderParams{
		AdventurerID: req.AdventurerID.Value,
		ItemID:       req.ItemID.Value,
		Quantity:     req.Quantity.Value,
	}

	outcome, err := s.store.ProcessOrder(r.Context(), req.IdempotencyKey.Value, params, orders.Evaluate)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrIdempotencyConflict):
			s.metrics.IncConflict()
			writeError(w, http.StatusConflict, "idempotency_conflict")
		case errors.Is(err, store.ErrAdventurerNotFound):
			writeError(w, http.StatusNotFound, "adventurer_not_found")
		case errors.Is(err, store.ErrItemNotFound):
			writeError(w, http.StatusNotFound, "item_not_found")
		default:
			s.logger.Error("process order failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error")
		}
		return
	}

	if outcome.Replayed {
		s.metrics.IncReplay(store.OperationOrder)
	} else if outcome.BusinessRejected {
		var errBody store.ErrorBody
		if err := json.Unmarshal(outcome.Body, &errBody); err == nil && errBody.Code != "" {
			s.metrics.IncBusinessRejection(errBody.Code)
		}
	} else if outcome.StatusCode == http.StatusOK {
		s.metrics.IncPayment()
	}

	writeRawJSON(w, outcome.StatusCode, outcome.Body)
}
