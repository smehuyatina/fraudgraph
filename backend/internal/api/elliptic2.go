package api

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"fraudgraph/internal/ellipticindex"
)

func (s *Server) EnableElliptic2Index(index *ellipticindex.Index) { s.background = index }

func (s *Server) mountElliptic2(routes *http.ServeMux) {
	routes.HandleFunc("GET /api/v1/elliptic2/index", func(w http.ResponseWriter, _ *http.Request) {
		if s.background == nil {
			write(w, http.StatusOK, map[string]bool{"configured": false})
			return
		}
		write(w, http.StatusOK, struct {
			Configured bool                   `json:"configured"`
			Index      ellipticindex.Manifest `json:"index"`
		}{Configured: true, Index: s.background.Manifest()})
	})
	routes.HandleFunc("GET /api/v1/elliptic2/neighborhood", s.elliptic2Neighborhood)
}

func (s *Server) elliptic2Neighborhood(w http.ResponseWriter, r *http.Request) {
	if s.background == nil {
		fail(w, http.StatusServiceUnavailable, "Elliptic2 background index is not configured")
		return
	}
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid lookup query")
		return
	}
	cluster, err := strconv.ParseUint(params.Get("cluster"), 10, 64)
	if err != nil {
		fail(w, http.StatusBadRequest, "cluster must be an unsigned 64-bit decimal ID")
		return
	}
	direction := ellipticindex.Direction(params.Get("direction"))
	if direction == "" {
		direction = ellipticindex.Outgoing
	}
	if direction != ellipticindex.Outgoing && direction != ellipticindex.Incoming {
		fail(w, http.StatusBadRequest, "direction must be outgoing or incoming")
		return
	}
	offset, limit := int64(0), 50
	if params.Has("offset") {
		offset, err = strconv.ParseInt(params.Get("offset"), 10, 64)
		if err != nil || offset < 0 || offset > ellipticindex.OfficialRows {
			fail(w, http.StatusBadRequest, "invalid lookup offset")
			return
		}
	}
	if params.Has("limit") {
		limit, err = strconv.Atoi(params.Get("limit"))
		if err != nil || limit < 1 || limit > ellipticindex.MaxLookup {
			fail(w, http.StatusBadRequest, "lookup limit must be between 1 and 1024")
			return
		}
	}
	page, err := s.background.Lookup(cluster, direction, offset, limit)
	if err != nil {
		slog.Error("Elliptic2 neighborhood lookup failed", "error", err)
		fail(w, http.StatusInternalServerError, "Elliptic2 neighborhood lookup failed")
		return
	}
	write(w, http.StatusOK, struct {
		Cluster   uint64                  `json:"cluster,string"`
		Direction ellipticindex.Direction `json:"direction"`
		Offset    int64                   `json:"offset"`
		ellipticindex.Page
	}{Cluster: cluster, Direction: direction, Offset: offset, Page: page})
}
