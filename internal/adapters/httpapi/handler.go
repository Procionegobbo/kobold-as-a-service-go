package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/domain"
	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/ports"
)

type handler struct {
	svc ports.KoboldService
	log *slog.Logger
}

// generateRequest is the optional JSON body.
type generateRequest struct {
	Language *string `json:"language"`
}

// koboldResponse is the public JSON contract, the same keys as the
// original Laravel service.
type koboldResponse struct {
	Name    string `json:"KoboldName"`
	Surname string `json:"KoboldSurname"`
	Origin  string `json:"KoboldOrigin"`
	Color   string `json:"KoboldColor"`
	Trait   string `json:"SpecialTrait"`
	Kinship string `json:"KoboldKinship"`
	Dish    string `json:"KoboldDish"`
	Story   string `json:"KoboldStory"`
	Job     string `json:"KoboldJob"`
}

const maxBody = 1 << 10 // the body is {"language":"xx"}: 1 KiB is plenty

func (h *handler) generateKobold(w http.ResponseWriter, r *http.Request) {
	var req generateRequest
	body := http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		// io.EOF means an empty body, which is allowed.
		writeJSON(w, http.StatusBadRequest, errorBody{Error: "Request body must be a JSON object."})
		return
	}
	lang := ""
	if req.Language != nil {
		lang = *req.Language
		if lang == "" {
			// Laravel's "sometimes|string|size:2" refuses an explicit "".
			writeValidation(w)
			return
		}
	}

	k, used, err := h.svc.Generate(r.Context(), lang)
	switch {
	case err == nil:
	case errors.Is(err, domain.ErrInvalidLanguage):
		writeValidation(w)
		return
	case errors.Is(err, domain.ErrGrammarUnavailable):
		h.log.Error("grammar unavailable", "err", err)
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "Grammar file could not be loaded."})
		return
	case errors.Is(err, domain.ErrMalformedOutput):
		h.log.Error("malformed output", "err", err)
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "Generated output was not valid JSON."})
		return
	default:
		h.log.Error("generation failed", "err", err)
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "Internal server error."})
		return
	}

	w.Header().Set("Content-Language", string(used))
	writeJSON(w, http.StatusOK, toResponse(k))
}

func toResponse(k domain.Kobold) koboldResponse {
	return koboldResponse{
		Name: k.Name, Surname: k.Surname, Origin: k.Origin, Color: k.Color,
		Trait: k.Trait, Kinship: k.Kinship, Dish: k.Dish, Story: k.Story, Job: k.Job,
	}
}

type errorBody struct {
	Error string `json:"error"`
}

// validationBody mimics Laravel's 422 payload so existing clients keep
// working.
type validationBody struct {
	Message string              `json:"message"`
	Errors  map[string][]string `json:"errors"`
}

func writeValidation(w http.ResponseWriter) {
	msg := "The language field must be exactly two letters."
	writeJSON(w, http.StatusUnprocessableEntity, validationBody{
		Message: msg,
		Errors:  map[string][]string{"language": {msg}},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false) // keep "l'uovo" readable instead of '
	_ = enc.Encode(v)
}
