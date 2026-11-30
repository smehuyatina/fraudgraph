package datasets

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResumePreviewAndDeduplicate(t *testing.T) {
	root := filepath.Join(t.TempDir(), "vault")
	store, err := Open(root, "", 64<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("blockchain,address\nbitcoin,synthetic-example\n")
	create := func(name string) Dataset {
		t.Helper()
		item, err := store.Create(name, []File{{Name: name + ".csv", Size: int64(len(payload))}})
		if err != nil {
			t.Fatal(err)
		}
		return item
	}
	first := create("first")
	defer store.Close()
	if _, err := store.Put(first.ID, 0, 0, 12, bytes.NewReader(payload[:3])); !errors.Is(err, ErrInvalid) {
		t.Fatal("short request accepted", err)
	}
	if _, err := store.Put(first.ID, 0, 0, 12, bytes.NewReader(payload[:12])); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, "", 64<<20, 0); err == nil {
		t.Fatal("concurrent writers accepted")
	}
	store.Close()
	// Restart and recover the committed offset.
	store, err = Open(root, "", 64<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.Put(first.ID, 0, 0, 12, bytes.NewReader(payload[:12])); !errors.Is(err, ErrConflict) {
		t.Fatal("stale offset accepted", err)
	}
	if _, err := store.Put(first.ID, 0, 12, int64(len(payload)-12), bytes.NewReader(payload[12:])); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Seal(t.Context(), first.ID); err != nil {
		t.Fatal(err)
	}
	preview, err := store.Preview(first.ID)
	if err != nil || preview.Type != "blockchain_addresses" || preview.Status != "sample_matched" {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	second := create("renamed")
	if _, err := store.Put(second.ID, 0, 0, int64(len(payload)), bytes.NewReader(payload)); err != nil {
		t.Fatal(err)
	}
	if d, err := store.Seal(t.Context(), second.ID); !errors.Is(err, ErrDuplicate) || d.DuplicateOf != first.ID {
		t.Fatalf("duplicates: %+v %v", d, err)
	}
	if err := store.Delete(first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(first.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestArchiveLimitsAndSamples(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "vault"), "", 32<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, tc := range []struct {
		name, path, contents string
		valid                bool
	}{
		{"valid", "bundle/elliptic_txs_classes.csv", "txId,class\n11,unknown\n", true},
		{"traversal", "../out.csv", "txId,class\n11,unknown\n", false},
		{"expansion", "large.csv", strings.Repeat("a", 4<<20), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data bytes.Buffer
			z := zip.NewWriter(&data)
			f, err := z.Create(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(f, tc.contents); err != nil {
				t.Fatal(err)
			}
			if err = z.Close(); err != nil {
				t.Fatal(err)
			}
			item, err := store.Create(tc.name, []File{{Name: "input.zip", Size: int64(data.Len())}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = store.Put(item.ID, 0, 0, int64(data.Len()), &data); err != nil {
				t.Fatal(err)
			}
			if _, err = store.Seal(t.Context(), item.ID); err != nil {
				t.Fatal(err)
			}
			preview, err := store.Preview(item.ID)
			if tc.valid {
				if err != nil || preview.Type != "elliptic1" || len(preview.Missing) != 2 {
					t.Fatalf("preview: %+v %v", preview, err)
				}
			} else if !errors.Is(err, ErrInvalid) {
				t.Fatal("invalid zip accepted", err)
			}
		})
	}
}

func TestPrivateRootAndBudget(t *testing.T) {
	web := t.TempDir()
	if _, err := Open(filepath.Join(web, "private"), web, 8<<20, 0); err == nil {
		t.Fatal("nested root accepted")
	}
	root := filepath.Join(t.TempDir(), "vault")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root, "", 8<<20, 0); err == nil {
		t.Fatal("world readable root accepted")
	}
	store, err := Open(filepath.Join(t.TempDir(), "vault"), "", 8<<20, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.Create("first", []File{{Name: "one.csv", Size: 6 << 20}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create("second", []File{{Name: "two.csv", Size: 3 << 20}}); !errors.Is(err, ErrCapacity) {
		t.Fatal("reserved capacity not counted", err)
	}
}
