package httpapi

import (
	"errors"
	"net/http"

	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

func (s *Server) handleCreditLoot(w http.ResponseWriter, r *http.Request) {
	adventurerID := r.PathValue("id")
	if !validID(adventurerID) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	var key strictNonEmptyString
	var goldEarned strictPositiveInt
	err := decodeStrictJSON(w, r, map[string]any{
		"idempotency_key": &key,
		"gold_earned":     &goldEarned,
	})
	if err != nil || len(key.Value) > maxKeyBytes {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	params := store.LootParams{
		AdventurerID: adventurerID,
		GoldEarned:   goldEarned.Value,
	}

	outcome, err := s.store.ProcessLoot(r.Context(), key.Value, params)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrBalanceOverflow):
			writeError(w, http.StatusBadRequest, "invalid_request")
		case errors.Is(err, store.ErrIdempotencyConflict):
			s.metrics.IncConflict()
			writeError(w, http.StatusConflict, "idempotency_conflict")
		case errors.Is(err, store.ErrAdventurerNotFound):
			writeError(w, http.StatusNotFound, "adventurer_not_found")
		default:
			s.logger.Error("process loot failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal_error")
		}
		return
	}

	if outcome.Replayed {
		s.metrics.IncReplay(store.OperationLoot)
	} else if outcome.StatusCode == http.StatusOK {
		s.metrics.IncLootCredit()
	}

	writeRawJSON(w, outcome.StatusCode, outcome.Body)
}
