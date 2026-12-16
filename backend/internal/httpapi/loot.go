package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/azevich/one_eyed_beholder/backend/internal/store"
)

type lootRequestDTO struct {
	IdempotencyKey strictNonEmptyString `json:"idempotency_key"`
	GoldEarned     strictPositiveInt    `json:"gold_earned"`
}

func (s *Server) handleCreditLoot(w http.ResponseWriter, r *http.Request) {
	adventurerID := r.PathValue("id")
	if strings.TrimSpace(adventurerID) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	var req lootRequestDTO
	if err := decodeStrictJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if !req.IdempotencyKey.Set || !req.GoldEarned.Set {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}

	params := store.LootParams{
		AdventurerID: adventurerID,
		GoldEarned:   req.GoldEarned.Value,
	}

	outcome, err := s.store.ProcessLoot(r.Context(), req.IdempotencyKey.Value, params)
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
