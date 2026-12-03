// Package ellipticindex stores two sorted, disk-backed adjacency files.
package ellipticindex

import (
	"encoding/binary"
	"io"
)

const (
	OfficialRows    = 196_215_606
	formatVersion   = 1
	recordBytes     = 24
	directoryStride = 4096
	runRows         = 1 << 20
)

type Edge struct {
	Source      uint64 `json:"source,string"`
	Target      uint64 `json:"target,string"`
	Transaction uint64 `json:"transaction_id,string"`
}

type Manifest struct {
	Version      int    `json:"version"`
	Rows         int64  `json:"rows"`
	ArchiveBytes int64  `json:"archive_bytes"`
	CSVBytes     uint64 `json:"csv_bytes"`
	CSVCRC32     string `json:"csv_crc32"`
}

func compare(a, b Edge) int {
	if a.Source < b.Source || a.Source == b.Source && (a.Target < b.Target || a.Target == b.Target && a.Transaction < b.Transaction) {
		return -1
	}
	if a != b {
		return 1
	}
	return 0
}

func decode(record []byte) Edge {
	return Edge{binary.LittleEndian.Uint64(record), binary.LittleEndian.Uint64(record[8:]), binary.LittleEndian.Uint64(record[16:])}
}

func writeEdge(writer io.Writer, edge Edge, record []byte) error {
	binary.LittleEndian.PutUint64(record, edge.Source)
	binary.LittleEndian.PutUint64(record[8:], edge.Target)
	binary.LittleEndian.PutUint64(record[16:], edge.Transaction)
	_, err := writer.Write(record)
	return err
}
