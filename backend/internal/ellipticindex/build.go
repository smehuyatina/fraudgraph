package ellipticindex

import (
	"archive/zip"
	"bufio"
	"bytes"
	"container/heap"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

const (
	maxArchiveBytes = 25_000_000_000
	maxCSVBytes     = 90_000_000_000
	maxLineBytes    = 128 << 10
)

// Build commits a private index directory after validating the input and both sorted files.
func Build(ctx context.Context, archivePath, destination string, expectedRows int64, progress func(string, int64)) (Manifest, error) {
	if expectedRows < 1 || expectedRows > OfficialRows {
		return Manifest{}, errors.New("expected rows outside supported bounds")
	}
	if err := mustBeAbsent(destination); err != nil {
		return Manifest{}, err
	}
	lock, err := os.OpenFile(destination+".lock", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Manifest{}, err
	}
	lock.Close()
	defer os.Remove(destination + ".lock")
	stage, err := os.MkdirTemp(filepath.Dir(destination), ".elliptic-index-")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(stage)
	runs, err := os.MkdirTemp(stage, "runs-")
	if err != nil {
		return Manifest{}, err
	}
	manifest, forward, reverse, err := makeRuns(ctx, archivePath, runs, expectedRows, progress)
	if err != nil {
		return Manifest{}, err
	}
	if err := mergeRuns(ctx, forward, filepath.Join(stage, "outgoing"), manifest.Rows, progress); err != nil {
		return Manifest{}, err
	}
	if err := mergeRuns(ctx, reverse, filepath.Join(stage, "incoming"), manifest.Rows, progress); err != nil {
		return Manifest{}, err
	}
	if err := os.RemoveAll(runs); err != nil {
		return Manifest{}, err
	}
	content, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Manifest{}, err
	}
	if err := os.WriteFile(filepath.Join(stage, "manifest.json"), append(content, '\n'), 0600); err != nil {
		return Manifest{}, err
	}
	if err := ctx.Err(); err != nil {
		return Manifest{}, err
	}
	if err := mustBeAbsent(destination); err != nil {
		return Manifest{}, err
	}
	if err := os.Rename(stage, destination); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func mustBeAbsent(path string) error {
	_, err := os.Lstat(path)
	if err == nil {
		return fmt.Errorf("index already exists: %s", path)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func makeRuns(ctx context.Context, archivePath, dir string, expectedRows int64, progress func(string, int64)) (Manifest, []string, []string, error) {
	stat, err := os.Stat(archivePath)
	if err != nil {
		return Manifest{}, nil, nil, err
	}
	if stat.Size() > maxArchiveBytes {
		return Manifest{}, nil, nil, errors.New("archive exceeds 25 GB")
	}
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return Manifest{}, nil, nil, err
	}
	defer archive.Close()
	if len(archive.File) != 1 || filepath.Base(archive.File[0].Name) != "background_edges.csv" {
		return Manifest{}, nil, nil, errors.New("expected a ZIP containing only background_edges.csv")
	}
	member := archive.File[0]
	if member.Method != zip.Deflate || member.UncompressedSize64 == 0 || member.UncompressedSize64 > maxCSVBytes {
		return Manifest{}, nil, nil, errors.New("expected a nonempty DEFLATE CSV of at most 90 GB")
	}
	raw, err := member.Open()
	if err != nil {
		return Manifest{}, nil, nil, err
	}
	defer raw.Close()
	scanner := bufio.NewScanner(raw)
	scanner.Buffer(make([]byte, maxLineBytes), maxLineBytes)
	if !scanner.Scan() {
		return Manifest{}, nil, nil, errors.New("missing CSV header")
	}
	header := bytes.TrimPrefix(scanner.Bytes(), []byte("\xef\xbb\xbf"))
	if !bytes.Equal(header, []byte("clId1,clId2,txId")) && !bytes.HasPrefix(header, []byte("clId1,clId2,txId,")) {
		return Manifest{}, nil, nil, errors.New("unexpected background CSV header")
	}
	capacity := int(min(int64(runRows), expectedRows))
	batch := make([]Edge, 0, capacity)
	var forward, reverse []string
	flush := func() error {
		first := filepath.Join(dir, fmt.Sprintf("out-%04d", len(forward)))
		second := filepath.Join(dir, fmt.Sprintf("in-%04d", len(reverse)))
		if err := storeRun(first, batch); err != nil {
			return err
		}
		for i := range batch {
			batch[i].Source, batch[i].Target = batch[i].Target, batch[i].Source
		}
		if err := storeRun(second, batch); err != nil {
			return err
		}
		forward = append(forward, first)
		reverse = append(reverse, second)
		batch = batch[:0]
		return ctx.Err()
	}
	var rows int64
	for scanner.Scan() {
		if rows == expectedRows {
			return Manifest{}, nil, nil, fmt.Errorf("archive has more than %d edges", expectedRows)
		}
		edge, err := parseEdge(scanner.Bytes())
		if err != nil {
			return Manifest{}, nil, nil, fmt.Errorf("background edge %d: %w", rows+1, err)
		}
		batch = append(batch, edge)
		rows++
		if rows%65536 == 0 {
			if err := ctx.Err(); err != nil {
				return Manifest{}, nil, nil, err
			}
		}
		if len(batch) == cap(batch) {
			if err := flush(); err != nil {
				return Manifest{}, nil, nil, err
			}
		}
		if rows%10_000_000 == 0 && progress != nil {
			progress("scan", rows)
		}
	}
	if err := scanner.Err(); err != nil {
		return Manifest{}, nil, nil, err
	}
	if rows != expectedRows {
		return Manifest{}, nil, nil, fmt.Errorf("expected %d edges, read %d", expectedRows, rows)
	}
	if len(batch) > 0 {
		if err := flush(); err != nil {
			return Manifest{}, nil, nil, err
		}
	}
	return Manifest{formatVersion, rows, stat.Size(), member.UncompressedSize64, fmt.Sprintf("%08x", member.CRC32)}, forward, reverse, nil
}

func parseEdge(line []byte) (Edge, error) {
	source, rest, ok := bytes.Cut(line, []byte{','})
	if !ok {
		return Edge{}, errors.New("missing target separator")
	}
	target, rest, ok := bytes.Cut(rest, []byte{','})
	if !ok {
		return Edge{}, errors.New("missing transaction separator")
	}
	transaction, _, _ := bytes.Cut(rest, []byte{','})
	from, errFrom := strconv.ParseUint(string(source), 10, 64)
	to, errTo := strconv.ParseUint(string(target), 10, 64)
	tx, errTx := strconv.ParseUint(string(transaction), 10, 64)
	if errFrom != nil || errTo != nil || errTx != nil {
		return Edge{}, errors.New("invalid unsigned numeric identifier")
	}
	return Edge{from, to, tx}, nil
}

func storeRun(path string, rows []Edge) error {
	slices.SortFunc(rows, compare)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := bufio.NewWriterSize(file, 1<<20)
	record := make([]byte, recordBytes)
	for _, edge := range rows {
		if err := writeEdge(writer, edge, record); err != nil {
			return err
		}
	}
	return writer.Flush()
}

type cursor struct {
	reader *bufio.Reader
	edge   Edge
	record [recordBytes]byte
}

func (c *cursor) advance() error {
	if _, err := io.ReadFull(c.reader, c.record[:]); err != nil {
		return err
	}
	c.edge = decode(c.record[:])
	return nil
}

type runHeap []*cursor

func (h runHeap) Len() int           { return len(h) }
func (h runHeap) Less(i, j int) bool { return compare(h[i].edge, h[j].edge) < 0 }
func (h runHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *runHeap) Push(value any)    { *h = append(*h, value.(*cursor)) }
func (h *runHeap) Pop() any {
	last := (*h)[len(*h)-1]
	(*h)[len(*h)-1] = nil
	*h = (*h)[:len(*h)-1]
	return last
}

func mergeRuns(ctx context.Context, paths []string, path string, expected int64, progress func(string, int64)) error {
	queue := make(runHeap, 0, len(paths))
	for _, run := range paths {
		file, err := os.Open(run)
		if err != nil {
			return err
		}
		defer file.Close()
		cursor := &cursor{reader: bufio.NewReaderSize(file, 64<<10)}
		if err := cursor.advance(); err != nil {
			return err
		}
		queue = append(queue, cursor)
	}
	heap.Init(&queue)
	out, err := os.OpenFile(path+".bin", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer out.Close()
	directory, err := os.OpenFile(path+".keys", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer directory.Close()
	writer := bufio.NewWriterSize(out, 1<<20)
	keys := bufio.NewWriter(directory)
	record := make([]byte, recordBytes)
	var rows int64
	for queue.Len() > 0 {
		current := queue[0]
		if rows%directoryStride == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
			binary.LittleEndian.PutUint64(record, current.edge.Source)
			if _, err := keys.Write(record[:8]); err != nil {
				return err
			}
		}
		if err := writeEdge(writer, current.edge, record); err != nil {
			return err
		}
		rows++
		if rows%20_000_000 == 0 && progress != nil {
			progress(filepath.Base(path), rows)
		}
		switch err := current.advance(); {
		case err == nil:
			heap.Fix(&queue, 0)
		case errors.Is(err, io.EOF):
			heap.Pop(&queue)
		default:
			return err
		}
	}
	if rows != expected {
		return fmt.Errorf("merged %d edges, expected %d", rows, expected)
	}
	return errors.Join(writer.Flush(), keys.Flush(), out.Sync(), directory.Sync())
}
