package datasets

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const ChunkSize = 4 << 20
const maxDatasets = 128

var (
	ErrInvalid   = errors.New("invalid dataset or upload chunk")
	ErrNotFound  = errors.New("dataset not found")
	ErrConflict  = errors.New("upload offset or dataset state changed")
	ErrCapacity  = errors.New("dataset limit or free disk reserve reached")
	ErrDuplicate = errors.New("identical dataset already exists")
	idPattern    = regexp.MustCompile("^[a-f0-9]{32}$")
)

type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Offset int64  `json:"offset"`
	SHA256 string `json:"sha256,omitempty"`
}

type Dataset struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Files       []File    `json:"files"`
	Created     time.Time `json:"created"`
	SHA256      string    `json:"sha256,omitempty"`
	DuplicateOf string    `json:"duplicate_of,omitempty"`
}

type Store struct {
	lock           *os.File
	closed         sync.Once
	scans          *Scanner
	root           string
	limit, reserve int64
	mu             sync.Mutex
}

func Open(root, public string, limit, reserve int64) (*Store, error) {
	if root == "" || limit < ChunkSize || reserve < 0 {
		return nil, ErrInvalid
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	root, err := canonical(root)
	if err != nil {
		return nil, err
	}
	if public != "" {
		web, err := canonical(public)
		if err != nil {
			return nil, err
		}
		if inside(web, root) || inside(root, web) {
			return nil, errors.New("dataset and static roots must be separate")
		}
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("dataset root must be private (0700)")
	}
	lock, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errors.New("dataset storage is already in use")
	}
	return &Store{root: root, limit: limit, reserve: reserve, lock: lock}, nil
}

func (s *Store) StateDirectory() string { return s.root }

func (s *Store) Close() {
	s.closed.Do(func() {
		if s.scans != nil {
			s.scans.stop()
			s.scans.workers.Wait()
		}
		s.lock.Close()
	})
}

func canonical(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

func inside(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func (s *Store) freeEnough(n int64) bool {
	var disk syscall.Statfs_t
	return syscall.Statfs(s.root, &disk) == nil &&
		uint64(disk.Bavail)*uint64(disk.Bsize) >= uint64(n)+uint64(s.reserve)
}

func (s *Store) Create(name string, files []File) (Dataset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 160 || len(files) == 0 || len(files) > 64 {
		return Dataset{}, ErrInvalid
	}
	clean := make([]File, 0, len(files))
	names := make(map[string]bool)
	var total int64
	for _, f := range files {
		key := strings.ToLower(f.Name)
		if f.Name == "" || len(f.Name) > 180 || strings.ContainsAny(f.Name, "/\\:\x00\r\n") || names[key] {
			return Dataset{}, ErrInvalid
		}
		switch filepath.Ext(key) {
		case ".csv", ".json", ".zip", ".parquet":
		default:
			return Dataset{}, ErrInvalid
		}
		if f.Size <= 0 || f.Size > s.limit-total {
			return Dataset{}, ErrCapacity
		}
		total += f.Size
		names[key] = true
		clean = append(clean, File{Name: f.Name, Size: f.Size})
	}
	items, err := s.list()
	if err != nil {
		return Dataset{}, err
	}
	if len(items) >= maxDatasets {
		return Dataset{}, ErrCapacity
	}
	var used int64
	for _, d := range items {
		for _, f := range d.Files {
			used += f.Size
		}
	}
	if used > s.limit-total || !s.freeEnough(total) {
		return Dataset{}, ErrCapacity
	}
	id, err := newID()
	if err != nil {
		return Dataset{}, err
	}
	d := Dataset{ID: id, Name: name, Files: clean, Created: time.Now().UTC()}
	if err := os.Mkdir(s.dir(d.ID), 0700); err != nil {
		return Dataset{}, err
	}
	if err := s.save(d); err != nil {
		os.RemoveAll(s.dir(d.ID))
		return Dataset{}, err
	}
	return d, nil
}

func newID() (string, error) {
	var id [16]byte
	_, err := rand.Read(id[:])
	return hex.EncodeToString(id[:]), err
}

func (s *Store) List() ([]Dataset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list()
}

func (s *Store) list() ([]Dataset, error) {
	dirs, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	datasets := make([]Dataset, 0)
	for _, entry := range dirs {
		if !entry.IsDir() || !idPattern.MatchString(entry.Name()) {
			continue
		}
		d, err := s.load(entry.Name())
		if errors.Is(err, ErrNotFound) { // No manifest committed before a process interruption.
			continue
		}
		if err != nil {
			return nil, err
		}
		datasets = append(datasets, d)
	}
	sort.Slice(datasets, func(i, j int) bool { return datasets[i].Created.After(datasets[j].Created) })
	return datasets, nil
}

func (s *Store) Get(id string) (Dataset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(id)
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.load(id); err != nil {
		return err
	}
	if s.scans != nil {
		s.scans.mu.Lock()
		active := s.scans.active(id)
		s.scans.mu.Unlock()
		if active {
			return ErrConflict
		}
	}
	return os.RemoveAll(s.dir(id))
}

func (s *Store) Put(id string, index int, offset, length int64, body io.Reader) (Dataset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.load(id)
	if err != nil {
		return d, err
	}
	if index < 0 || index >= len(d.Files) || length <= 0 || length > ChunkSize {
		return d, ErrInvalid
	}
	f := &d.Files[index]
	if d.SHA256 != "" || offset != f.Offset {
		return d, ErrConflict
	}
	if length > f.Size-offset {
		return d, ErrInvalid
	}
	if !s.freeEnough(length) {
		return d, ErrCapacity
	}
	dest, err := os.OpenFile(s.file(id, index), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return d, err
	}
	defer dest.Close()
	// Offsets describe committed bytes. Discard any tail left by an interrupted request.
	if err := dest.Truncate(offset); err != nil {
		return d, err
	}
	if _, err := dest.Seek(offset, io.SeekStart); err != nil {
		return d, err
	}
	if _, err := io.CopyN(dest, body, length); err != nil {
		dest.Truncate(offset)
		return d, ErrInvalid
	}
	if err := dest.Sync(); err != nil {
		return d, err
	}
	f.Offset += length
	return d, s.save(d)
}

func (s *Store) Seal(ctx context.Context, id string) (Dataset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.load(id)
	if err != nil {
		return d, err
	}
	if d.SHA256 != "" {
		if d.DuplicateOf != "" {
			return d, ErrDuplicate
		}
		return d, nil
	}
	parts := make([]string, 0, len(d.Files))
	for i := range d.Files {
		f := &d.Files[i]
		if f.Offset != f.Size {
			return d, ErrConflict
		}
		src, err := os.Open(s.file(id, i))
		if err != nil {
			return d, err
		}
		hash := sha256.New()
		n, err := io.Copy(hash, contextReader{ctx, src})
		src.Close()
		if err != nil || n != f.Size {
			return d, ErrInvalid
		}
		f.SHA256 = hex.EncodeToString(hash.Sum(nil))
		parts = append(parts, f.SHA256)
	}
	sort.Strings(parts)
	digest := sha256.Sum256([]byte(strings.Join(parts, "")))
	d.SHA256 = hex.EncodeToString(digest[:])
	items, err := s.list()
	if err != nil {
		return d, err
	}
	for _, other := range items {
		if other.ID != id && other.SHA256 == d.SHA256 && other.DuplicateOf == "" {
			d.DuplicateOf = other.ID
			break
		}
	}
	if err := s.save(d); err != nil {
		return d, err
	}
	if d.DuplicateOf != "" {
		return d, ErrDuplicate
	}
	return d, nil
}

type contextReader struct {
	ctx context.Context
	src io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

func (s *Store) dir(id string) string { return filepath.Join(s.root, id) }
func (s *Store) file(id string, index int) string {
	return filepath.Join(s.dir(id), fmt.Sprintf("file-%d", index))
}

func (s *Store) load(id string) (Dataset, error) {
	var d Dataset
	if !idPattern.MatchString(id) {
		return d, ErrNotFound
	}
	raw, err := os.ReadFile(filepath.Join(s.dir(id), "manifest.json"))
	if errors.Is(err, os.ErrNotExist) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	return d, json.Unmarshal(raw, &d)
}

func (s *Store) save(d Dataset) error {
	return saveJSON(s.dir(d.ID), "manifest.json", d)
}

func saveJSON(dir, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".metadata-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}
