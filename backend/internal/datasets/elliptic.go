package datasets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const ellipticNodeLimit = 300_000
const ellipticEdgeLimit = 500_000
const neighborhoodLimit = 64

var errMissingAsset = errors.New("required file is missing")

type EllipticSummary struct {
	Nodes             int               `json:"nodes"`
	Edges             int               `json:"edges"`
	Components        int               `json:"weak_components"`
	Labels            map[string]int    `json:"source_labels"`
	TimeSteps         map[int]int       `json:"time_steps"`
	Root              string            `json:"neighborhood_root"`
	Neighborhood      []TransactionNode `json:"neighborhood"`
	NeighborhoodEdges []TransactionEdge `json:"neighborhood_edges"`
	Truncated         bool              `json:"neighborhood_truncated"`
}
type TransactionNode struct {
	ID       string `json:"id"`
	TimeStep int    `json:"time_step"`
	Label    string `json:"source_label"`
	In       int    `json:"in_degree"`
	Out      int    `json:"out_degree"`
}
type TransactionEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}
type ellipticNode struct {
	step    int
	label   string
	in, out []uint64
}
type ellipticNetwork struct {
	nodes map[uint64]*ellipticNode
	edges int
}

func (e *Scanner) elliptic1(ctx context.Context, job Scan) ([]ScanFile, *EllipticSummary, *ellipticNetwork, error) {
	item, err := e.store.Get(job.DatasetID)
	if err != nil {
		return nil, nil, nil, err
	}
	net := ellipticNetwork{nodes: make(map[uint64]*ellipticNode)}
	result := make([]ScanFile, 0, 3)
	var total int64
	for _, task := range []struct {
		name   string
		limit  int64
		header bool
		parse  func(int64, []string) error
	}{
		{"elliptic_txs_features.csv", ellipticNodeLimit, false, net.features},
		{"elliptic_txs_classes.csv", ellipticNodeLimit, true, net.labels},
		{"elliptic_txs_edgelist.csv", ellipticEdgeLimit, true, net.edgesFromCSV},
	} {
		err := e.store.readNamedCSV(item, task.name, func(src io.Reader) error {
			count, err := walkCSV(contextReader{ctx, src}, task.limit, task.header, task.parse, func(count int64) {
				e.progress(job.ID, total+count)
			})
			total += count
			e.progress(job.ID, total)
			result = append(result, ScanFile{Name: task.name, Records: count})
			return err
		})
		if err != nil {
			return result, nil, nil, err
		}
	}
	for _, node := range net.nodes {
		if node.label == "" {
			return result, nil, nil, errors.New("Some transactions have no row in the source label file.")
		}
	}
	return result, net.summarize(), &net, nil
}

func (s *Store) readNamedCSV(d Dataset, wanted string, read func(io.Reader) error) error {
	found := false
	match := func(name string, src io.Reader) error {
		if !strings.EqualFold(path.Base(name), wanted) {
			return nil
		}
		if found {
			return errors.New("More than one file matches " + wanted)
		}
		found = true
		return read(src)
	}
	for i, f := range d.Files {
		filename := s.file(d.ID, i)
		if strings.EqualFold(path.Ext(f.Name), ".zip") {
			if err := visitZIP(filename, match); err != nil {
				return err
			}
		} else if strings.EqualFold(f.Name, wanted) {
			src, err := os.Open(filename)
			if err != nil {
				return errors.New("Stored file could not be opened.")
			}
			err = match(f.Name, src)
			src.Close()
			if err != nil {
				return err
			}
		}
	}
	if !found {
		return fmt.Errorf("%w: %s", errMissingAsset, wanted)
	}
	return nil
}

func (g *ellipticNetwork) features(_ int64, row []string) error {
	if len(row) != 167 {
		return errors.New("Elliptic1 features require a transaction ID, timestep, and 165 feature columns.")
	}
	id, idErr := strconv.ParseUint(row[0], 10, 64)
	step, stepErr := strconv.Atoi(row[1])
	if idErr != nil || stepErr != nil || step < 1 || step > 49 {
		return errors.New("Invalid Elliptic1 transaction ID or timestep.")
	}
	if g.nodes[id] != nil {
		return errors.New("Duplicate transaction ID in Elliptic1 features.")
	}
	g.nodes[id] = &ellipticNode{step: step}
	return nil
}
func (g *ellipticNetwork) labels(index int64, row []string) error {
	if index == -1 {
		return checkEllipticHeader(row, "txId", "class")
	}
	id, err := strconv.ParseUint(row[0], 10, 64)
	node := g.nodes[id]
	if err != nil || node == nil || node.label != "" {
		return errors.New("Invalid or repeated transaction in Elliptic1 labels.")
	}
	switch row[1] {
	case "1":
		node.label = "illicit"
	case "2":
		node.label = "licit"
	case "unknown":
		node.label = "unknown"
	default:
		return errors.New("Unrecognized Elliptic1 source label.")
	}
	return nil
}
func (g *ellipticNetwork) edgesFromCSV(index int64, row []string) error {
	if index == -1 {
		return checkEllipticHeader(row, "txId1", "txId2")
	}
	from, a := strconv.ParseUint(row[0], 10, 64)
	to, b := strconv.ParseUint(row[1], 10, 64)
	u, v := g.nodes[from], g.nodes[to]
	if a != nil || b != nil || u == nil || v == nil {
		return errors.New("Elliptic1 edge references an unknown transaction.")
	}
	u.out = append(u.out, to)
	v.in = append(v.in, from)
	g.edges++
	return nil
}
func checkEllipticHeader(row []string, first, second string) error {
	if len(row) != 2 || !strings.EqualFold(row[0], first) || !strings.EqualFold(row[1], second) {
		return errors.New("Invalid Elliptic1 CSV header.")
	}
	return nil
}

func (g ellipticNetwork) summarize() *EllipticSummary {
	out := &EllipticSummary{Nodes: len(g.nodes), Edges: g.edges, Labels: map[string]int{"unknown": 0, "licit": 0, "illicit": 0},
		TimeSteps: make(map[int]int), Neighborhood: []TransactionNode{}, NeighborhoodEdges: []TransactionEdge{}}
	var root uint64
	best := -1
	seen := make(map[uint64]bool, len(g.nodes))
	for id, node := range g.nodes {
		out.Labels[node.label]++
		out.TimeSteps[node.step]++
		degree := len(node.in) + len(node.out)
		if degree > best || degree == best && id < root {
			root, best = id, degree
		}
		if !seen[id] {
			out.Components++
			g.walk(id, seen, len(g.nodes))
		}
	}
	out.Root = strconv.FormatUint(root, 10)
	local := make(map[uint64]bool, neighborhoodLimit)
	neighborhood, cut := g.walk(root, local, neighborhoodLimit)
	out.Truncated = cut
	for _, id := range neighborhood {
		node := g.nodes[id]
		key := strconv.FormatUint(id, 10)
		out.Neighborhood = append(out.Neighborhood, TransactionNode{key, node.step, node.label, len(node.in), len(node.out)})
		targets := slices.Clone(node.out)
		sort.Slice(targets, func(i, j int) bool { return targets[i] < targets[j] })
		for _, to := range targets {
			if local[to] {
				if len(out.NeighborhoodEdges) == 256 {
					out.Truncated = true
					break
				}
				out.NeighborhoodEdges = append(out.NeighborhoodEdges, TransactionEdge{key, strconv.FormatUint(to, 10)})
			}
		}
	}
	return out
}
func (g ellipticNetwork) walk(root uint64, seen map[uint64]bool, limit int) ([]uint64, bool) {
	if g.nodes[root] == nil {
		return nil, false
	}
	queue := []uint64{root}
	seen[root] = true
	truncated := false
	for i := 0; i < len(queue); i++ {
		node := g.nodes[queue[i]]
		for _, edges := range [][]uint64{node.in, node.out} {
			next := edges
			if limit == neighborhoodLimit {
				next = slices.Clone(edges)
				slices.Sort(next)
			}
			for _, neighbor := range next {
				if seen[neighbor] {
					continue
				}
				if len(queue) == limit {
					truncated = true
					continue
				}
				seen[neighbor] = true
				queue = append(queue, neighbor)
			}
		}
	}
	return queue, truncated
}
