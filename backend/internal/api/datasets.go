package api

import (
	"errors"
	"net/http"
	"strconv"

	"fraudgraph/internal/datasets"
)

func (s *Server) EnableDatasets(store *datasets.Store, scanner *datasets.Scanner) {
	s.datasets, s.scanner = store, scanner
}

func (s *Server) mountDatasets(routes *http.ServeMux) {
	route := func(pattern string, handler http.HandlerFunc) {
		routes.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if s.datasets == nil {
				fail(w, http.StatusServiceUnavailable, "dataset storage is disabled")
				return
			}
			handler(w, r)
		})
	}
	route("GET /api/v1/datasets", func(w http.ResponseWriter, r *http.Request) {
		items, err := s.datasets.List()
		if !datasetError(w, err) {
			page(w, r, items)
		}
	})
	route("POST /api/v1/datasets/upload", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Name  string          `json:"name"`
			Files []datasets.File `json:"files"`
		}
		if read(w, r, 24<<10, &input) {
			item, err := s.datasets.Create(input.Name, input.Files)
			if !datasetError(w, err) {
				write(w, http.StatusCreated, item)
			}
		}
	})
	route("GET /api/v1/datasets/{id}", func(w http.ResponseWriter, r *http.Request) {
		item, err := s.datasets.Get(r.PathValue("id"))
		if !datasetError(w, err) {
			write(w, http.StatusOK, item)
		}
	})
	route("PUT /api/v1/datasets/{id}/files/{index}", func(w http.ResponseWriter, r *http.Request) {
		i, indexErr := strconv.Atoi(r.PathValue("index"))
		offset, offsetErr := strconv.ParseInt(r.Header.Get("Upload-Offset"), 10, 64)
		if indexErr != nil || offsetErr != nil || offset < 0 {
			datasetError(w, datasets.ErrInvalid)
			return
		}
		item, err := s.datasets.Put(r.PathValue("id"), i, offset, r.ContentLength, http.MaxBytesReader(w, r.Body, datasets.ChunkSize))
		if !datasetError(w, err) {
			write(w, http.StatusOK, item)
		}
	})
	route("POST /api/v1/datasets/{id}/validate", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		item, err := s.datasets.Seal(r.Context(), id)
		if errors.Is(err, datasets.ErrDuplicate) {
			write(w, http.StatusConflict, map[string]any{"error": err.Error(), "duplicate_of": item.DuplicateOf})
			return
		}
		if !datasetError(w, err) {
			preview, err := s.datasets.Preview(id)
			if !datasetError(w, err) {
				write(w, http.StatusOK, preview)
			}
		}
	})
	route("GET /api/v1/datasets/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		preview, err := s.datasets.Preview(r.PathValue("id"))
		if !datasetError(w, err) {
			write(w, http.StatusOK, preview)
		}
	})
	route("GET /api/v1/datasets/{id}/addresses", func(w http.ResponseWriter, r *http.Request) {
		addresses, err := s.datasets.Addresses(r.Context(), r.PathValue("id"))
		if !datasetError(w, err) {
			write(w, http.StatusOK, addresses)
		}
	})
	route("DELETE /api/v1/datasets/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !datasetError(w, s.datasets.Delete(r.PathValue("id"))) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

func datasetError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, datasets.ErrModelQuality):
		fail(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, datasets.ErrInvalid):
		fail(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, datasets.ErrConflict):
		fail(w, http.StatusConflict, err.Error())
	case errors.Is(err, datasets.ErrNotFound):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, datasets.ErrCapacity):
		fail(w, http.StatusInsufficientStorage, err.Error())
	default:
		fail(w, http.StatusInternalServerError, "dataset storage operation failed")
	}
	return true
}
