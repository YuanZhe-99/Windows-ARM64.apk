package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"testing"
)

// buildTestExt4 constructs a minimal valid 4 KiB-block ext4 image containing:
// - root directory `/` (inode 2) -> `sub` (inode 12), `link.txt` (inode 15 -> `sub/hello.txt`)
// - `sub/hello.txt` (inode 13, extent leaf, 2 blocks + partial tail)
// - `sub/sparse.bin` (inode 14, extent depth-1 index with sparse gap + uninitialized extent)
func buildTestExt4(t *testing.T, hello []byte) []byte {
	t.Helper()
	const (
		bs        = 4096
		numBlocks = 16
		bgdtBlk   = 1
		itableBlk = 2
		rootBlk   = 4
		subBlk    = 5
		helloBlk0 = 6 // 2 blocks: 6, 7
		idxBlk    = 8
		sparseBlk = 9
		inodeSize = 256
	)
	img := make([]byte, numBlocks*bs)

	// Superblock at offset 1024
	sb := img[1024:2048]
	binary.LittleEndian.PutUint32(sb[0x00:0x04], 32) // s_inodes_count
	binary.LittleEndian.PutUint32(sb[0x04:0x08], numBlocks)
	binary.LittleEndian.PutUint32(sb[0x14:0x18], 0)  // s_first_data_block (0 for 4 KiB)
	binary.LittleEndian.PutUint32(sb[0x18:0x1C], 2)  // s_log_block_size -> 4096
	binary.LittleEndian.PutUint32(sb[0x20:0x24], 32) // s_blocks_per_group
	binary.LittleEndian.PutUint32(sb[0x28:0x2C], 32) // s_inodes_per_group
	binary.LittleEndian.PutUint16(sb[0x38:0x3A], ext4SuperMagic)
	binary.LittleEndian.PutUint32(sb[0x4C:0x50], 1) // s_rev_level = dynamic
	binary.LittleEndian.PutUint16(sb[0x58:0x5A], inodeSize)
	binary.LittleEndian.PutUint32(sb[0x60:0x64], ext4Incompat64|0x40)
	binary.LittleEndian.PutUint16(sb[0xFE:0x100], 64) // s_desc_size

	// Block group 0 descriptor at block 1
	desc := img[bgdtBlk*bs : bgdtBlk*bs+64]
	binary.LittleEndian.PutUint32(desc[0x08:0x0C], itableBlk)

	writeInode := func(ino uint32, mode uint16, size uint64, flags uint32, blockData []byte) {
		off := itableBlk*bs + int(ino-1)*inodeSize
		raw := img[off : off+inodeSize]
		binary.LittleEndian.PutUint16(raw[0x00:0x02], mode)
		binary.LittleEndian.PutUint32(raw[0x04:0x08], uint32(size))
		binary.LittleEndian.PutUint32(raw[0x20:0x24], flags)
		if mode&ext4ModeTypeMask == ext4ModeReg {
			binary.LittleEndian.PutUint32(raw[0x6C:0x70], uint32(size>>32))
		}
		copy(raw[0x28:0x64], blockData)
	}

	makeLeaf := func(entries ...ext4Extent) []byte {
		b := make([]byte, 12+len(entries)*12)
		binary.LittleEndian.PutUint16(b[0:2], ext4ExtentMagic)
		binary.LittleEndian.PutUint16(b[2:4], uint16(len(entries)))
		binary.LittleEndian.PutUint16(b[4:6], uint16(max(4, len(entries))))
		binary.LittleEndian.PutUint16(b[6:8], 0)
		for i, ex := range entries {
			e := b[12+i*12 : 24+i*12]
			binary.LittleEndian.PutUint32(e[0:4], ex.logical)
			rawLen := uint16(ex.length)
			if ex.uninit {
				rawLen += 32768
			}
			binary.LittleEndian.PutUint16(e[4:6], rawLen)
			binary.LittleEndian.PutUint16(e[6:8], uint16(ex.start>>32))
			binary.LittleEndian.PutUint32(e[8:12], uint32(ex.start))
		}
		return b
	}

	writeDir := func(blk int, entries []struct {
		ino  uint32
		name string
	}) {
		buf := img[blk*bs : (blk+1)*bs]
		off := 0
		for i, e := range entries {
			recLen := (8 + len(e.name) + 3) &^ 3
			if i == len(entries)-1 {
				recLen = bs - off
			}
			binary.LittleEndian.PutUint32(buf[off:off+4], e.ino)
			binary.LittleEndian.PutUint16(buf[off+4:off+6], uint16(recLen))
			buf[off+6] = byte(len(e.name))
			copy(buf[off+8:off+8+len(e.name)], e.name)
			off += recLen
		}
	}

	// Root directory (inode 2)
	writeDir(rootBlk, []struct {
		ino  uint32
		name string
	}{
		{2, "."},
		{2, ".."},
		{12, "sub"},
		{15, "link.txt"},
	})
	writeInode(2, ext4ModeDir|0o755, bs, ext4ExtentsFlag, makeLeaf(ext4Extent{logical: 0, length: 1, start: rootBlk}))

	// Subdirectory (inode 12)
	writeDir(subBlk, []struct {
		ino  uint32
		name string
	}{
		{12, "."},
		{2, ".."},
		{13, "hello.txt"},
		{14, "sparse.bin"},
	})
	writeInode(12, ext4ModeDir|0o755, bs, ext4ExtentsFlag, makeLeaf(ext4Extent{logical: 0, length: 1, start: subBlk}))

	// hello.txt (inode 13)
	copy(img[helloBlk0*bs:], hello)
	writeInode(13, ext4ModeReg|0o644, uint64(len(hello)), ext4ExtentsFlag, makeLeaf(ext4Extent{logical: 0, length: 2, start: helloBlk0}))

	// sparse.bin (inode 14): depth-1 extent tree pointing to idxBlk
	// logical block 0 = hole (zeros), logical block 1 = uninit (zeros), logical block 2 = sparseBlk
	copy(img[sparseBlk*bs:], []byte("END!"))
	idxNode := make([]byte, 24)
	binary.LittleEndian.PutUint16(idxNode[0:2], ext4ExtentMagic)
	binary.LittleEndian.PutUint16(idxNode[2:4], 1)
	binary.LittleEndian.PutUint16(idxNode[4:6], 4)
	binary.LittleEndian.PutUint16(idxNode[6:8], 1)
	binary.LittleEndian.PutUint32(idxNode[12:16], 1)
	binary.LittleEndian.PutUint32(idxNode[16:20], idxBlk)
	copy(img[idxBlk*bs:], makeLeaf(
		ext4Extent{logical: 1, length: 1, start: 0, uninit: true},
		ext4Extent{logical: 2, length: 1, start: sparseBlk},
	))
	writeInode(14, ext4ModeReg|0o644, 2*bs+4, ext4ExtentsFlag, idxNode)

	// Fast inline symlink link.txt -> sub/hello.txt (inode 15)
	target := "sub/hello.txt"
	writeInode(15, ext4ModeSymlink|0o777, uint64(len(target)), 0, []byte(target))

	return img
}

func TestExt4ReadFilesAndSymlink(t *testing.T) {
	want := bytes.Repeat([]byte("ARM64-ART-"), 500) // 5000 bytes (> 1 block)
	img := buildTestExt4(t, want)
	fs, err := OpenExt4(bytes.NewReader(img), int64(len(img)))
	if err != nil {
		t.Fatalf("OpenExt4: %v", err)
	}

	got, err := fs.ReadFile("/sub/hello.txt")
	if err != nil {
		t.Fatalf("ReadFile hello.txt: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("hello.txt mismatch: got %d bytes, want %d", len(got), len(want))
	}

	viaLink, err := fs.ReadFile("/link.txt")
	if err != nil {
		t.Fatalf("ReadFile symlink: %v", err)
	}
	if !bytes.Equal(viaLink, want) {
		t.Fatal("symlink contents mismatch")
	}

	sparse, err := fs.ReadFile("/sub/sparse.bin")
	if err != nil {
		t.Fatalf("ReadFile sparse.bin: %v", err)
	}
	if len(sparse) != 2*4096+4 {
		t.Fatalf("sparse.bin length=%d, want %d", len(sparse), 2*4096+4)
	}
	for i := range 2 * 4096 {
		if sparse[i] != 0 {
			t.Fatalf("sparse.bin[%d]=%d, want 0", i, sparse[i])
		}
	}
	if string(sparse[2*4096:]) != "END!" {
		t.Fatalf("sparse.bin tail=%q, want END!", string(sparse[2*4096:]))
	}

	if _, err := fs.ReadFile("/sub/does-not-exist"); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestExt4RejectsBadMagic(t *testing.T) {
	bad := make([]byte, 4096)
	if _, err := OpenExt4(bytes.NewReader(bad), int64(len(bad))); err == nil {
		t.Fatal("expected error for invalid ext4 magic")
	}
}

func TestReaderTreeSHA256IgnoresTarOrderAndTimestamps(t *testing.T) {
	makeTarGz := func(modTime int64, reverse bool) []byte {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		gz.ModTime = gz.ModTime.Add(1)
		tw := tar.NewWriter(gz)
		files := []struct{ name, body string }{
			{"a/one.txt", "hello\n"},
			{"b/two.txt", "world\n"},
		}
		if reverse {
			files[0], files[1] = files[1], files[0]
		}
		for _, f := range files {
			hdr := &tar.Header{Name: f.name, Size: int64(len(f.body)), Mode: 0o644, Typeflag: tar.TypeReg}
			hdr.ModTime = hdr.ModTime.Add(1)
			if err := tw.WriteHeader(hdr); err != nil {
				t.Fatal(err)
			}
			if _, err := tw.Write([]byte(f.body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}

	h1, err := readerTreeSHA256(bytes.NewReader(makeTarGz(100, false)))
	if err != nil {
		t.Fatal(err)
	}
	h2, err := readerTreeSHA256(bytes.NewReader(makeTarGz(999, true)))
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatalf("deterministic tree hash differed: %s vs %s", h1, h2)
	}
}
