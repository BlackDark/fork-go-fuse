// Copyright 2026 the Go-FUSE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package fs

import (
	"syscall"
	"testing"
)

// newTestIdentityTable returns a mapIdentityTable with a root node
// registered under nodeid 1.
func newTestIdentityTable() (*mapIdentityTable, *nodeEntry) {
	var t mapIdentityTable
	t.initIdentityTable(0)
	root := &Inode{nodeId: 1, stableAttr: StableAttr{Mode: syscall.S_IFDIR, Ino: 1}}
	t.registerRoot(root)
	return &t, t.nodes[1]
}

func TestMapIdentityTableNodeOOB(t *testing.T) {
	tab, _ := newTestIdentityTable()

	_, f := tab.node(1, 9999)
	if f != nil {
		t.Fatalf("OOB fh: want nil fileEntry, got %#v", f)
	}

	_, f0 := tab.node(1, 0)
	if f0 == nil {
		t.Fatal("fh==0: want placeholder fileEntry, got nil")
	}
}

func TestMapIdentityTableFirstOpenFileStale(t *testing.T) {
	tab, e := newTestIdentityTable()
	e.openFiles = []uint32{9999}

	fh, done := tab.firstOpenFile(e)
	done()
	if fh != nil {
		t.Fatalf("stale openFiles: want nil handle, got %#v", fh)
	}
}

func TestMapIdentityTableDetachFileDefensive(t *testing.T) {
	t.Run("oobFh", func(t *testing.T) {
		tab, _ := newTestIdentityTable()
		e, entry := tab.detachFile(1, 9999)
		if e == nil {
			t.Fatal("want nodeEntry")
		}
		if entry != nil {
			t.Fatalf("OOB fh: want nil entry, got %#v", entry)
		}
	})

	t.Run("emptyOpenFiles", func(t *testing.T) {
		tab, e := newTestIdentityTable()
		fe := tab.registerFile(e, "h", 0)
		e.openFiles = e.openFiles[:0]

		got, entry := tab.detachFile(1, uint64(fe.fh))
		if got == nil {
			t.Fatal("want nodeEntry")
		}
		if entry != nil {
			t.Fatalf("empty openFiles: want nil entry, got %#v", entry)
		}
	})

	t.Run("corruptNodeIndexLinearFind", func(t *testing.T) {
		tab, e := newTestIdentityTable()
		fe1 := tab.registerFile(e, "a", 0)
		fe2 := tab.registerFile(e, "b", 0)
		// Corrupt nodeIndex but leave fh in openFiles.
		fe1.nodeIndex = 99

		got, entry := tab.detachFile(1, uint64(fe1.fh))
		if got == nil {
			t.Fatal("want nodeEntry")
		}
		if entry != fe1 {
			t.Fatalf("want fe1, got %#v", entry)
		}
		for _, h := range e.openFiles {
			if h == fe1.fh {
				t.Fatal("fe1.fh still in openFiles after detach")
			}
		}
		if len(e.openFiles) != 1 || e.openFiles[0] != fe2.fh {
			t.Fatalf("openFiles after detach: got %v, want [%d]", e.openFiles, fe2.fh)
		}
		if fe2.nodeIndex != 0 {
			t.Fatalf("fe2.nodeIndex: got %d, want 0", fe2.nodeIndex)
		}
	})

	t.Run("fhNotInOpenFiles", func(t *testing.T) {
		tab, e := newTestIdentityTable()
		fe := tab.registerFile(e, "ghost", 0)
		e.openFiles = []uint32{} // clear without recycling

		// Re-populate a different openFiles entry so len!=0, but
		// without fe.fh present.
		other := tab.registerFile(e, "other", 0)
		e.openFiles = []uint32{other.fh}
		other.nodeIndex = 0
		fe.nodeIndex = 0 // points at other, not itself

		got, entry := tab.detachFile(1, uint64(fe.fh))
		if got == nil {
			t.Fatal("want nodeEntry")
		}
		if entry != nil {
			t.Fatalf("fh not in openFiles: want nil entry, got %#v", entry)
		}
		if len(e.openFiles) != 1 || e.openFiles[0] != other.fh {
			t.Fatalf("openFiles mutated: got %v", e.openFiles)
		}
	})

	t.Run("happyPathMidSlot", func(t *testing.T) {
		tab, e := newTestIdentityTable()
		fe1 := tab.registerFile(e, "a", 0)
		fe2 := tab.registerFile(e, "b", 0)
		fe3 := tab.registerFile(e, "c", 0)

		got, entry := tab.detachFile(1, uint64(fe2.fh))
		if got == nil || entry != fe2 {
			t.Fatalf("want fe2, got entry=%#v", entry)
		}
		if len(e.openFiles) != 2 {
			t.Fatalf("openFiles len: got %d want 2", len(e.openFiles))
		}
		for _, h := range e.openFiles {
			if h == fe2.fh {
				t.Fatal("fe2 still listed")
			}
		}
		// Mid-slot detach swap-removes: remaining [fe1, fe3].
		if e.openFiles[0] != fe1.fh || e.openFiles[1] != fe3.fh {
			t.Fatalf("openFiles=%v want [%d %d]", e.openFiles, fe1.fh, fe3.fh)
		}
		if fe3.nodeIndex != 1 {
			t.Fatalf("fe3.nodeIndex=%d want 1", fe3.nodeIndex)
		}
	})
}

func TestMapIdentityTableRecycleReuse(t *testing.T) {
	tab, e := newTestIdentityTable()
	fe := tab.registerFile(e, "old", 0)
	fh := fe.fh

	got, entry := tab.detachFile(1, uint64(fh))
	if entry != fe {
		t.Fatalf("detach: want fe, got %#v", entry)
	}
	if got == nil {
		t.Fatal("want nodeEntry")
	}
	tab.recycleFile(fh)

	_, after := tab.node(1, uint64(fh))
	if after != nil {
		t.Fatalf("after recycle: want nil slot, got %#v", after)
	}

	fe2 := tab.registerFile(e, "new", 0)
	if fe2.fh != fh {
		t.Fatalf("reuse: got fh %d want %d", fe2.fh, fh)
	}
	_, live := tab.node(1, uint64(fh))
	if live != fe2 {
		t.Fatalf("node after reuse: got %#v want fe2", live)
	}
}
