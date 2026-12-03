package ellipticindex

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
)

type Direction string

const (
	Outgoing  Direction = "outgoing"
	Incoming  Direction = "incoming"
	MaxLookup           = 1024
)

type adjacency struct {
	file *os.File
	keys []uint64
}

type Index struct {
	manifest           Manifest
	outgoing, incoming adjacency
}

type Page struct {
	Edges      []Edge `json:"edges"`
	NextOffset *int64 `json:"next_offset,omitempty"`
}

// Open checks the manifest and reads only the sparse directories into memory.
func Open(path string) (*Index, error) {
	manifest, err := os.Open(filepath.Join(path, "manifest.json"))
	if err != nil {
		return nil, err
	}
	defer manifest.Close()
	var info Manifest
	if err := json.NewDecoder(io.LimitReader(manifest, 4096)).Decode(&info); err != nil {
		return nil, err
	}
	if info.Version != formatVersion || info.Rows < 1 || info.Rows > OfficialRows {
		return nil, errors.New("invalid index manifest")
	}
	outgoing, err := openAdjacency(path, Outgoing, info.Rows)
	if err != nil {
		return nil, err
	}
	incoming, err := openAdjacency(path, Incoming, info.Rows)
	if err != nil {
		outgoing.file.Close()
		return nil, err
	}
	return &Index{manifest: info, outgoing: outgoing, incoming: incoming}, nil
}

func openAdjacency(root string, direction Direction, rows int64) (adjacency, error) {
	prefix := filepath.Join(root, string(direction))
	keysFile, err := os.Open(prefix + ".keys")
	if err != nil {
		return adjacency{}, err
	}
	defer keysFile.Close()
	bytesExpected := ((rows + directoryStride - 1) / directoryStride) * 8
	raw, err := io.ReadAll(io.LimitReader(keysFile, bytesExpected+1))
	if err != nil {
		return adjacency{}, err
	}
	if int64(len(raw)) != bytesExpected {
		return adjacency{}, errors.New("unexpected sparse directory size")
	}
	keys := make([]uint64, len(raw)/8)
	for i := range keys {
		keys[i] = binary.LittleEndian.Uint64(raw[i*8:])
	}
	if !slices.IsSorted(keys) {
		return adjacency{}, errors.New("sparse directory is out of order")
	}
	file, err := os.Open(prefix + ".bin")
	if err != nil {
		return adjacency{}, err
	}
	stat, err := file.Stat()
	if err != nil {
		file.Close()
		return adjacency{}, err
	}
	if !stat.Mode().IsRegular() || stat.Size() != rows*recordBytes {
		file.Close()
		return adjacency{}, errors.New("unexpected adjacency file size")
	}
	return adjacency{file: file, keys: keys}, nil
}

func (i *Index) Close() error {
	return errors.Join(i.outgoing.file.Close(), i.incoming.file.Close())
}

func (i *Index) Manifest() Manifest { return i.manifest }

// Lookup pages one cluster's edges by neighbor ID and then transaction ID.
func (i *Index) Lookup(cluster uint64, direction Direction, offset int64, limit int) (Page, error) {
	if offset < 0 || limit < 1 || limit > MaxLookup {
		return Page{}, errors.New("lookup offset or limit outside supported bounds")
	}
	target := i.outgoing
	switch direction {
	case Incoming:
		target = i.incoming
	case Outgoing:
	default:
		return Page{}, fmt.Errorf("unknown direction %q", direction)
	}
	rows := i.manifest.Rows
	first, err := target.lowerBound(cluster, rows)
	if err != nil {
		return Page{}, err
	}
	page := Page{Edges: []Edge{}}
	if offset >= rows-first {
		return page, nil
	}
	start := first + offset
	count := int(min(int64(limit+1), rows-start))
	payload := make([]byte, count*recordBytes)
	if _, err := target.file.ReadAt(payload, start*recordBytes); err != nil {
		return Page{}, err
	}
	for index := range count {
		edge := decode(payload[index*recordBytes:])
		if edge.Source != cluster {
			break
		}
		if index == limit {
			next := offset + int64(limit)
			page.NextOffset = &next
			break
		}
		if direction == Incoming {
			edge.Source, edge.Target = edge.Target, edge.Source
		}
		page.Edges = append(page.Edges, edge)
	}
	return page, nil
}

func (a adjacency) lowerBound(cluster uint64, rows int64) (int64, error) {
	sample := sort.Search(len(a.keys), func(i int) bool { return a.keys[i] >= cluster })
	lo, hi := int64(max(0, sample-1))*directoryStride, rows
	if sample < len(a.keys) {
		hi = int64(sample)*directoryStride + 1
	}
	var field [8]byte
	for lo < hi {
		mid := lo + (hi-lo)/2
		if _, err := a.file.ReadAt(field[:], mid*recordBytes); err != nil {
			return 0, err
		}
		if binary.LittleEndian.Uint64(field[:]) < cluster {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, nil
}
