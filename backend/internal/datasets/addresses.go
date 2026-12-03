package datasets

import (
	"context"
	"io"
	"path"
	"strings"

	"fraudgraph/internal/chainabuse"
)

type Addresses struct {
	Items   []chainabuse.Address `json:"items"`
	Skipped int                  `json:"invalid_rows"`
	Records int64                `json:"records"`
}

func (s *Store) Addresses(ctx context.Context, id string) (Addresses, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := Addresses{Items: make([]chainabuse.Address, 0)}
	d, err := s.load(id)
	if err != nil {
		return list, err
	}
	if d.SHA256 == "" || len(d.Files) != 1 || !strings.EqualFold(path.Ext(d.Files[0].Name), ".csv") {
		return list, ErrInvalid
	}
	seen := make(map[chainabuse.Address]bool)
	err = s.readNamedCSV(d, strings.ToLower(d.Files[0].Name), func(src io.Reader) error {
		var chain, address int
		n, err := walkCSV(contextReader{ctx, src}, 50_000, true, func(index int64, row []string) error {
			if index == -1 {
				if !hasHeaders(row, "blockchain", "address") || len(row) != 2 {
					return ErrInvalid
				}
				for i, col := range row {
					if strings.EqualFold(strings.TrimSpace(col), "blockchain") {
						chain = i
					} else {
						address = i
					}
				}
				return nil
			}
			candidate, err := chainabuse.Normalize(chainabuse.Address{Chain: row[chain], Address: row[address]})
			if err != nil {
				list.Skipped++
				return nil
			}
			if !seen[candidate] {
				if len(list.Items) == 200 {
					return ErrCapacity
				}
				list.Items = append(list.Items, candidate)
				seen[candidate] = true
			}
			return nil
		}, func(int64) {})
		list.Records = n
		return err
	})
	return list, err
}
