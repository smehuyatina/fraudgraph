package api

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
)

func (s *Server) LoadEvaluation(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("could not open model evaluation")
	}
	defer f.Close()
	const limit = 256 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit || !json.Valid(data) {
		return errors.New("invalid model evaluation artifact")
	}
	s.evaluation = data
	return nil
}
func (s *Server) modelEvaluation(w http.ResponseWriter, _ *http.Request) {
	if len(s.evaluation) == 0 {
		fail(w, 404, "evaluation artifact unavailable")
		return
	}
	write(w, 200, json.RawMessage(s.evaluation))
}
