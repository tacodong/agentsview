package server

import (
	"log"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"go.kenn.io/agentsview/internal/attention"
)

// registerAttentionRoute serves the Needs Attention view. The route is
// hidden from the OpenAPI contract so this fork-only endpoint leaves the
// contract digest, and the API version records that track it, as upstream
// has them.
func (s *Server) registerAttentionRoute() {
	s.handleHTTP(&huma.Operation{
		Method:  http.MethodGet,
		Path:    "/api/v1/attention",
		Summary: "List recent sessions that need their user",
		Hidden:  true,
	}, s.handleAttention)
}

func (s *Server) handleAttention(w http.ResponseWriter, r *http.Request) {
	report, err := attention.Collect(r.Context(), s.db, time.Now())
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		log.Printf("attention: %v", err)
		writeError(w, http.StatusInternalServerError, "could not build the attention list")
		return
	}
	writeJSON(w, http.StatusOK, report)
}
