package datasets

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

const maxResearchGroups = 32
const maxResearchTrainSample = 512
const maxResearchNodes = 128
const maxResearchEdges = 256

type ResearchOptions struct {
	Sample    int    `json:"sample"`
	Seed      uint32 `json:"seed"`
	Component string `json:"component,omitempty"`
}
type ResearchSummary struct {
	EdgeSource string          `json:"edge_source"`
	Options    ResearchOptions `json:"options"`
	Components []ResearchGroup `json:"components"`
}
type ResearchGroup struct {
	ID          string            `json:"id"`
	SourceLabel string            `json:"source_label"`
	Nodes       []string          `json:"nodes"`
	Edges       []TransactionEdge `json:"edges"`
	Truncated   bool              `json:"truncated"`
}
type researchState struct {
	train       bool
	classSample [2][]uint64
	classSeen   [2]int
	options     ResearchOptions
	rng         *rand.Rand
	sample      []uint64
	labels      map[uint64]string
	groups      map[uint64]*ResearchGroup
	nodes       map[uint64][]uint64
	byGroup     map[uint64]map[uint64]bool
	byEdge      map[uint64]map[[2]uint64]bool
	fromColumn  int
	toColumn    int
	labelColumn int
}

func (e *Scanner) research(ctx context.Context, job Scan) ([]ScanFile, *ResearchSummary, error) {
	item, err := e.store.Get(job.DatasetID)
	if err != nil {
		return nil, nil, err
	}
	options := job.ResearchOptions
	state := researchState{train: job.Profile == "elliptic2_train", options: options, rng: rand.New(rand.NewPCG(uint64(options.Seed), 42)),
		labels: make(map[uint64]string), groups: make(map[uint64]*ResearchGroup), nodes: make(map[uint64][]uint64),
		byGroup: make(map[uint64]map[uint64]bool), byEdge: make(map[uint64]map[[2]uint64]bool)}
	files := make([]ScanFile, 0, 3)
	var total int64
	edgeSource := "background_edges.csv"
	for _, task := range []struct {
		name  string
		parse func(int64, []string) error
	}{
		{"connected_components.csv", state.component},
		{"nodes.csv", state.member},
		{"background_edges.csv", state.edge},
	} {
		if task.name == "nodes.csv" {
			if err := state.prepare(); err != nil {
				return files, nil, err
			}
		}
		readFile := func(name string) error {
			return e.store.readNamedCSV(item, name, func(src io.Reader) error {
				n, err := walkCSV(contextReader{ctx, src}, maxScanRecords-total, true, task.parse, func(n int64) { e.progress(job.ID, total+n) })
				total += n
				e.progress(job.ID, total)
				files = append(files, ScanFile{Name: name, Records: n})
				return err
			})
		}
		err := readFile(task.name)
		if errors.Is(err, errMissingAsset) && task.name == "background_edges.csv" {
			edgeSource = "edges.csv"
			err = readFile(edgeSource)
		}
		if err != nil {
			return files, nil, err
		}
	}
	result := &ResearchSummary{EdgeSource: edgeSource, Options: options, Components: make([]ResearchGroup, 0, len(state.sample))}
	for _, id := range state.sample {
		group := state.groups[id]
		if len(group.Nodes) == 0 {
			if state.train {
				continue
			}
			return files, nil, errors.New("A selected Elliptic2 component has no members in nodes.csv.")
		}
		slices.Sort(group.Nodes)
		slices.SortFunc(group.Edges, func(a, b TransactionEdge) int {
			from := strings.Compare(a.From, b.From)
			if from != 0 {
				return from
			}
			return strings.Compare(a.To, b.To)
		})
		result.Components = append(result.Components, *group)
	}
	return files, result, nil
}

func column(row []string, value string) int {
	for i, name := range row {
		if strings.EqualFold(strings.TrimSpace(name), value) {
			return i
		}
	}
	return -1
}
func (s *researchState) component(index int64, row []string) error {
	if index == -1 {
		s.labelColumn = column(row, "ccLabel")
		if len(row) < 2 || s.labelColumn <= 0 {
			return errors.New("Elliptic2 connected components require the source ID first and ccLabel.")
		}
		return nil
	}
	id, err := strconv.ParseUint(row[0], 10, 64)
	label := strings.ToLower(strings.TrimSpace(row[s.labelColumn]))
	if err != nil || label != "licit" && label != "suspicious" && label != "illicit" && label != "unknown" {
		return errors.New("Invalid Elliptic2 component ID or source label.")
	}
	if _, exists := s.labels[id]; exists || len(s.labels) >= 200_000 {
		return errors.New("Elliptic2 component IDs must be unique and fit the research limit.")
	}
	s.labels[id] = label
	if s.train {
		if label == "unknown" {
			return nil
		}
		index := 0
		if positiveLabel(label) {
			index = 1
		}
		s.classSeen[index]++
		selected := s.classSample[index]
		if len(selected) < s.options.Sample {
			selected = append(selected, id)
		} else if i := s.rng.IntN(s.classSeen[index]); i < s.options.Sample {
			selected[i] = id
		}
		s.classSample[index] = selected
		return nil
	}
	if s.options.Component != "" {
		return nil
	}
	if len(s.sample) < s.options.Sample {
		s.sample = append(s.sample, id)
	} else if i := s.rng.IntN(len(s.labels)); i < s.options.Sample {
		s.sample[i] = id
	}
	return nil
}
func (s *researchState) prepare() error {
	if s.train {
		s.sample = append(s.classSample[0], s.classSample[1]...)
	}
	if s.options.Component != "" {
		id, err := strconv.ParseUint(s.options.Component, 10, 64)
		if _, ok := s.labels[id]; err != nil || !ok {
			return errors.New("Selected Elliptic2 component is absent.")
		}
		s.sample = []uint64{id}
	}
	if len(s.sample) == 0 {
		return errors.New("The supplied Elliptic2 sample contains no labeled components.")
	}
	slices.Sort(s.sample)
	for _, id := range s.sample {
		s.groups[id] = &ResearchGroup{ID: strconv.FormatUint(id, 10), SourceLabel: s.labels[id], Nodes: []string{}, Edges: []TransactionEdge{}}
		s.byGroup[id] = make(map[uint64]bool)
		s.byEdge[id] = make(map[[2]uint64]bool)
	}
	return nil
}
func (s *researchState) member(index int64, row []string) error {
	if index == -1 {
		if len(row) < 2 {
			return errors.New("Elliptic2 node memberships require cluster and component ID columns.")
		}
		return nil
	}
	node, a := strconv.ParseUint(row[0], 10, 64)
	component, b := strconv.ParseUint(row[1], 10, 64)
	if a != nil || b != nil {
		return errors.New("Invalid Elliptic2 cluster or component ID.")
	}
	group := s.groups[component]
	if group == nil || s.byGroup[component][node] {
		return nil
	}
	if len(group.Nodes) >= maxResearchNodes {
		group.Truncated = true
		return nil
	}
	group.Nodes = append(group.Nodes, strconv.FormatUint(node, 10))
	s.nodes[node] = append(s.nodes[node], component)
	s.byGroup[component][node] = true
	return nil
}
func (s *researchState) edge(index int64, row []string) error {
	if index == -1 {
		s.fromColumn, s.toColumn = column(row, "clId1"), column(row, "clId2")
		if s.fromColumn < 0 || s.toColumn < 0 {
			return errors.New("Elliptic2 edge files require clId1 and clId2.")
		}
		return nil
	}
	from, a := strconv.ParseUint(row[s.fromColumn], 10, 64)
	to, b := strconv.ParseUint(row[s.toColumn], 10, 64)
	if a != nil || b != nil {
		return errors.New("Invalid Elliptic2 cluster in the edge file.")
	}
	key := [2]uint64{from, to}
	for _, component := range s.nodes[from] {
		group := s.groups[component]
		if !s.byGroup[component][to] || s.byEdge[component][key] {
			continue
		}
		if len(group.Edges) >= maxResearchEdges {
			group.Truncated = true
			continue
		}
		s.byEdge[component][key] = true
		group.Edges = append(group.Edges, TransactionEdge{strconv.FormatUint(from, 10), strconv.FormatUint(to, 10)})
	}
	return nil
}
