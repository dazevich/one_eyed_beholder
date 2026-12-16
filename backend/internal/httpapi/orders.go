package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/azevich/one_eyed_beholder/backend/internal/orders"
	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

func (s *Server) handlePurchaseItem(w http.ResponseWriter, r *http.Request) {
	var key strictNonEmptyString
	var adventurerID strictNonEmptyString
	var itemID strictNonEmptyString
	var quantity strictPositiveInt
	err := decodeStrictJSON(w, r, map[string]any{
		"idempotency_key": &key,
		"adventurer_id":   &adventurerID,
		"item_id":         &itemID,
		"quantity":        &quantity,
	})
	if err != nil || len(key.Value) > maxKeyBytes {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	params := store.OrderParams{
		AdventurerID: adventurerID.Value,
		ItemID:       itemID.Value,
		Quantity:     quantity.Value,
	}

	outcome, err := s.store.ProcessOrder(r.Context(), key.Value, params, orders.Evaluate)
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
