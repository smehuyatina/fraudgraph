package api

import (
	"errors"
	"net/http"

	"fraudgraph/internal/chainabuse"
)

func (s *Server) EnableChainabuse(client *chainabuse.Client) { s.chainabuse = client }

func (s *Server) mountIntelligence(routes *http.ServeMux) {
	const prefix = "/api/v1/intelligence/chainabuse"
	routes.HandleFunc("GET "+prefix+"/quota", func(w http.ResponseWriter, r *http.Request) {
		write(w, http.StatusOK, s.chainabuse.Quota())
	})
	routes.HandleFunc("POST "+prefix+"/preview", func(w http.ResponseWriter, r *http.Request) {
		var address chainabuse.Address
		if !read(w, r, 1024, &address) {
			return
		}
		result, err := s.chainabuse.Preview(address)
		if !intelligenceError(w, err) {
			write(w, http.StatusOK, result)
		}
	})
	routes.HandleFunc("POST "+prefix+"/screen", func(w http.ResponseWriter, r *http.Request) {
		if s.chainabuse == nil {
			fail(w, http.StatusServiceUnavailable, "Chainabuse is not configured")
			return
		}
		var input struct {
			chainabuse.Address
			Approval string `json:"approval"`
		}
		if !read(w, r, 1024, &input) {
			return
		}
		result, err := s.chainabuse.Screen(r.Context(), input.Address, input.Approval)
		if !intelligenceError(w, err) {
			write(w, http.StatusOK, result)
		}
	})
}

func intelligenceError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, chainabuse.ErrAddress):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, chainabuse.ErrApproval), errors.Is(err, chainabuse.ErrBusy):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, chainabuse.ErrQuota):
		fail(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, chainabuse.ErrKey), errors.Is(err, chainabuse.ErrProvider):
		fail(w, http.StatusBadGateway, err.Error())
	default:
		fail(w, http.StatusInternalServerError, "intelligence operation failed")
	}
	return true
}
