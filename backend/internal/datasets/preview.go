package datasets

import (
	"archive/zip"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
)

const previewBytes = 32 << 10
const maxArchiveFiles = 128
const maxArchiveBytes = 4 << 30

type Sample struct {
	Name    string     `json:"name"`
	Header  []string   `json:"header,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
	Warning string     `json:"warning,omitempty"`
}

type Preview struct {
	Type    string   `json:"type"`
	Status  string   `json:"status"`
	Missing []string `json:"missing,omitempty"`
	Files   []Sample `json:"files"`
}

func (s *Store) Preview(id string) (Preview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.load(id)
	if err != nil {
		return Preview{}, err
	}
	if d.SHA256 == "" {
		return Preview{}, ErrConflict
	}
	p := Preview{Type: "unknown", Status: "unrecognized", Files: make([]Sample, 0)}
	for i, f := range d.Files {
		if strings.EqualFold(path.Ext(f.Name), ".zip") {
			samples, err := zipSamples(s.file(id, i))
			if err != nil || len(samples)+len(p.Files) > maxArchiveFiles {
				return Preview{}, ErrInvalid
			}
			p.Files = append(p.Files, samples...)
			continue
		}
		src, err := os.Open(s.file(id, i))
		if err != nil {
			return Preview{}, err
		}
		p.Files = append(p.Files, sample(f.Name, src))
		src.Close()
	}
	recognize(&p)
	return p, nil
}

func zipSamples(filename string) ([]Sample, error) {
	samples := make([]Sample, 0)
	err := visitZIP(filename, func(name string, src io.Reader) error {
		samples = append(samples, sample(name, src))
		return nil
	})
	return samples, err
}

func visitZIP(filename string, visit func(string, io.Reader) error) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	tail := make([]byte, min(size, 65557))
	if _, err := f.ReadAt(tail, size-int64(len(tail))); err != nil {
		return err
	}
	found := false
	for i := len(tail) - 22; i >= 0; i-- {
		if string(tail[i:i+4]) != "PK\x05\x06" || int(binary.LittleEndian.Uint16(tail[i+20:])) != len(tail)-i-22 {
			continue
		}
		count := binary.LittleEndian.Uint16(tail[i+10:])
		dirSize := int64(binary.LittleEndian.Uint32(tail[i+12:]))
		dirOffset := int64(binary.LittleEndian.Uint32(tail[i+16:]))
		if count == 0 || count > maxArchiveFiles || dirSize > 1<<20 || dirOffset+dirSize != size-int64(len(tail))+int64(i) ||
			binary.LittleEndian.Uint32(tail[i+4:]) != 0 || binary.LittleEndian.Uint16(tail[i+8:]) != count {
			return ErrInvalid
		}
		found = true
		break
	}
	if !found {
		return ErrInvalid
	}
	z, err := zip.NewReader(f, size)
	if err != nil || len(z.File) > maxArchiveFiles {
		return ErrInvalid
	}
	var bytes uint64
	seen := make(map[string]bool)

	for _, member := range z.File {
		name := strings.TrimSuffix(member.Name, "/")
		if name == "" || name == "." || name == ".." || name != path.Clean(name) ||
			strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || strings.ContainsAny(name, "\\:\x00\r\n") {
			return ErrInvalid
		}
		if member.FileInfo().IsDir() {
			continue
		}
		if !member.Mode().IsRegular() || member.Flags&1 != 0 ||
			member.UncompressedSize64 > maxArchiveBytes-bytes ||
			member.UncompressedSize64/max(1, member.CompressedSize64) > 500 {
			return ErrInvalid
		}
		bytes += member.UncompressedSize64
		switch strings.ToLower(path.Ext(name)) {
		case ".csv", ".json", ".parquet":
		default:
			continue
		}
		key := strings.ToLower(path.Base(name))
		if seen[key] {
			return ErrInvalid
		}
		seen[key] = true
		src, err := member.Open()
		if err != nil {
			return err
		}
		err = visit(name, src)
		src.Close()
		if err != nil {
			return err
		}
	}
	if len(seen) == 0 {
		return ErrInvalid
	}
	return nil
}

func sample(name string, src io.Reader) Sample {
	out := Sample{Name: name}
	src = io.LimitReader(src, previewBytes)
	switch strings.ToLower(path.Ext(name)) {
	case ".parquet":
		out.Warning = "Parquet parsing is unavailable."
	case ".json":
		initial := make([]byte, 1)
		if _, err := io.ReadFull(src, initial); err != nil {
			out.Warning = "Could not read JSON."
			return out
		}
		data, err := io.ReadAll(src)
		if err != nil || len(data) == previewBytes-1 {
			out.Warning = "JSON exceeds the preview limit."
		} else if !json.Valid(append(initial, data...)) {
			out.Warning = "Malformed JSON."
		} else {
			out.Warning = "JSON syntax checked. Analysis schema is unverified."
		}
	case ".csv":
		rows := csv.NewReader(src)
		first, err := rows.Read()
		if err != nil || len(first) > 256 {
			out.Warning = "Could not read the CSV header within preview limits."
			return out
		}
		first[0] = strings.TrimPrefix(first[0], "\ufeff")
		out.Header = first
		for range 5 {
			row, err := rows.Read()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				out.Warning = "CSV sample contains an invalid or oversized record."
				break
			}
			out.Rows = append(out.Rows, row)
		}
	}
	return out
}

func recognize(p *Preview) {
	files := make(map[string]Sample, len(p.Files))
	for _, f := range p.Files {
		key := strings.ToLower(path.Base(f.Name))
		if _, exists := files[key]; exists {
			p.Status = "ambiguous_files"
			return
		}
		files[key] = f
	}
	elliptic := []string{"elliptic_txs_classes.csv", "elliptic_txs_edgelist.csv", "elliptic_txs_features.csv"}
	elliptic2 := []string{"background_edges.csv", "background_nodes.csv", "connected_components.csv", "edges.csv", "nodes.csv"}
	typed := func(names []string) bool {
		for _, name := range names {
			if _, ok := files[name]; ok {
				return true
			}
		}
		return false
	}
	var required []string
	edgeFile := "background_edges.csv"
	if _, background := files[edgeFile]; !background {
		if _, labeled := files["edges.csv"]; labeled {
			edgeFile = "edges.csv"
		}
	}
	switch {
	case typed(elliptic) && typed(elliptic2[:3]):
		p.Status = "ambiguous_files"
		return
	case typed(elliptic):
		p.Type, required = "elliptic1", elliptic
	case typed(elliptic2[:3]) || (len(files) == 2 && typed(elliptic2[3:4]) && typed(elliptic2[4:])):
		p.Type, required = "elliptic2", []string{"connected_components.csv", "nodes.csv", edgeFile}
	}
	for _, name := range required {
		if _, ok := files[name]; !ok {
			p.Missing = append(p.Missing, name)
		}
	}
	if len(p.Missing) != 0 {
		p.Status = "missing_files"
		return
	}
	if p.Type == "elliptic2" {
		p.Status = "schema_mismatch"
		if hasHeaders(files[edgeFile].Header, "clid1", "clid2") &&
			column(files["connected_components.csv"].Header, "ccLabel") > 0 && len(files["nodes.csv"].Header) >= 2 {
			p.Status = "research_sample_matched"
		}
		return
	}
	if p.Type == "elliptic1" {
		feature := files[elliptic[2]].Header
		if len(feature) == 167 && numeric(feature[0]) && numeric(feature[1]) &&
			hasHeaders(files[elliptic[0]].Header, "txid", "class") &&
			hasHeaders(files[elliptic[1]].Header, "txid1", "txid2") {
			p.Status = "sample_matched"
		} else {
			p.Status = "schema_mismatch"
		}
		return
	}
	if len(p.Files) == 1 {
		f := p.Files[0]
		switch {
		case hasHeaders(f.Header, "transaction_id", "sender", "receiver", "amount_minor", "currency", "timestamp"):
			p.Type, p.Status = "custom_transactions", "sample_matched"
		case hasHeaders(f.Header, "blockchain", "address"):
			p.Type, p.Status = "blockchain_addresses", "sample_matched"
		case len(f.Header) > 0:
			p.Type, p.Status = "custom_csv", "mapping_required"
		}
	}
}

func numeric(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}

func hasHeaders(header []string, required ...string) bool {
	fields := make(map[string]bool, len(header))
	for _, name := range header {
		name = strings.ToLower(strings.TrimSpace(name))
		if fields[name] {
			return false
		}
		fields[name] = true
	}
	for _, key := range required {
		if !fields[key] {
			return false
		}
	}
	return true
}
