// Package main implements Windows-ARM64.apk's pure-Go ART build input
// preparation tool (`tools/artprep`): extracting verified SDK 33 APEX boot
// JARs/ICU/tzdata directly from ext4 images and materializing the patched
// Android 13 r84 AOSP source tree on native Windows NTFS without WSL, Python
// or debugfs.
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
)

const (
	ext4SuperOffset  = 1024
	ext4SuperMagic   = 0xEF53
	ext4RootInode    = 2
	ext4Incompat64   = 0x0080
	ext4ExtentsFlag  = 0x00080000
	ext4ExtentMagic  = 0xF30A
	ext4ModeTypeMask = 0xF000
	ext4ModeDir      = 0x4000
	ext4ModeReg      = 0x8000
	ext4ModeSymlink  = 0xA000
)

// Ext4 provides read-only file lookup and extraction over a raw ext2/ext3/ext4 image.
type Ext4 struct {
	r              io.ReaderAt
	size           int64
	blockSize      uint64
	firstDataBlock uint64
	inodesPerGroup uint32
	inodeSize      uint32
	descSize       uint32
	inodesCount    uint32
}

type ext4Inode struct {
	mode   uint16
	size   uint64
	blocks uint32
	flags  uint32
	block  [60]byte
}

type ext4Extent struct {
	logical uint32
	length  uint32
	start   uint64
	uninit  bool
}

// OpenExt4 parses an ext2/ext3/ext4 superblock from r with total byte size imageSize.
// Inputs: r must support random reads across [0, imageSize).
// Returns: a ready read-only Ext4 handle, or an error if the superblock is invalid.
func OpenExt4(r io.ReaderAt, imageSize int64) (*Ext4, error) {
	if imageSize < ext4SuperOffset+1024 {
		return nil, errors.New("ext4: image smaller than superblock")
	}
	var sb [1024]byte
	if _, err := r.ReadAt(sb[:], ext4SuperOffset); err != nil {
		return nil, fmt.Errorf("ext4: read superblock: %w", err)
	}
	if magic := binary.LittleEndian.Uint16(sb[0x38:0x3A]); magic != ext4SuperMagic {
		return nil, fmt.Errorf("ext4: unexpected superblock magic 0x%04x", magic)
	}
	logBlockSize := binary.LittleEndian.Uint32(sb[0x18:0x1C])
	if logBlockSize > 6 {
		return nil, fmt.Errorf("ext4: unsupported log_block_size %d", logBlockSize)
	}
	blockSize := uint64(1024) << logBlockSize
	inodesCount := binary.LittleEndian.Uint32(sb[0x00:0x04])
	inodesPerGroup := binary.LittleEndian.Uint32(sb[0x28:0x2C])
	if inodesCount == 0 || inodesPerGroup == 0 {
		return nil, errors.New("ext4: zero inode geometry")
	}
	revLevel := binary.LittleEndian.Uint32(sb[0x4C:0x50])
	inodeSize := uint32(128)
	if revLevel >= 1 {
		if s := uint32(binary.LittleEndian.Uint16(sb[0x58:0x5A])); s >= 128 {
			inodeSize = s
		}
	}
	incompat := binary.LittleEndian.Uint32(sb[0x60:0x64])
	descSize := uint32(32)
	if incompat&ext4Incompat64 != 0 {
		if d := uint32(binary.LittleEndian.Uint16(sb[0xFE:0x100])); d >= 64 {
			descSize = d
		}
	}
	return &Ext4{
		r:              r,
		size:           imageSize,
		blockSize:      blockSize,
		firstDataBlock: uint64(binary.LittleEndian.Uint32(sb[0x14:0x18])),
		inodesPerGroup: inodesPerGroup,
		inodeSize:      inodeSize,
		descSize:       descSize,
		inodesCount:    inodesCount,
	}, nil
}

// ReadFile returns the full contents of the regular file at p inside the ext4 image.
func (fs *Ext4) ReadFile(p string) ([]byte, error) {
	ino, err := fs.resolve(p, 0)
	if err != nil {
		return nil, err
	}
	node, err := fs.readInode(ino)
	if err != nil {
		return nil, err
	}
	if node.mode&ext4ModeTypeMask != ext4ModeReg {
		return nil, fmt.Errorf("ext4: %q is not a regular file (mode 0%o)", p, node.mode)
	}
	if node.size > 512*1024*1024 {
		return nil, fmt.Errorf("ext4: %q exceeds ReadFile limit (%d bytes)", p, node.size)
	}
	var out strings.Builder
	out.Grow(int(node.size))
	if _, err := fs.copyInodeData(node, &out); err != nil {
		return nil, err
	}
	return []byte(out.String()), nil
}

// CopyFile streams the regular file at p inside the ext4 image into dst.
// Returns: the exact byte count written.
func (fs *Ext4) CopyFile(p string, dst io.Writer) (int64, error) {
	ino, err := fs.resolve(p, 0)
	if err != nil {
		return 0, err
	}
	node, err := fs.readInode(ino)
	if err != nil {
		return 0, err
	}
	if node.mode&ext4ModeTypeMask != ext4ModeReg {
		return 0, fmt.Errorf("ext4: %q is not a regular file (mode 0%o)", p, node.mode)
	}
	return fs.copyInodeData(node, dst)
}

func (fs *Ext4) readInode(ino uint32) (ext4Inode, error) {
	if ino == 0 || ino > fs.inodesCount {
		return ext4Inode{}, fmt.Errorf("ext4: inode %d out of range", ino)
	}
	group := uint64((ino - 1) / fs.inodesPerGroup)
	index := uint64((ino - 1) % fs.inodesPerGroup)

	// Block group descriptor table starts at the block immediately following the superblock.
	bgdtBlock := fs.firstDataBlock + 1
	descOff := int64(bgdtBlock*fs.blockSize + group*uint64(fs.descSize))
	desc := make([]byte, fs.descSize)
	if _, err := fs.r.ReadAt(desc, descOff); err != nil {
		return ext4Inode{}, fmt.Errorf("ext4: read group %d descriptor: %w", group, err)
	}
	inodeTable := uint64(binary.LittleEndian.Uint32(desc[0x08:0x0C]))
	if fs.descSize >= 64 {
		inodeTable |= uint64(binary.LittleEndian.Uint32(desc[0x28:0x2C])) << 32
	}

	inodeOff := int64(inodeTable*fs.blockSize + index*uint64(fs.inodeSize))
	raw := make([]byte, max(fs.inodeSize, 128))
	if _, err := fs.r.ReadAt(raw, inodeOff); err != nil {
		return ext4Inode{}, fmt.Errorf("ext4: read inode %d: %w", ino, err)
	}
	var node ext4Inode
	node.mode = binary.LittleEndian.Uint16(raw[0x00:0x02])
	sizeLo := uint64(binary.LittleEndian.Uint32(raw[0x04:0x08]))
	node.blocks = binary.LittleEndian.Uint32(raw[0x1C:0x20])
	node.flags = binary.LittleEndian.Uint32(raw[0x20:0x24])
	copy(node.block[:], raw[0x28:0x64])
	if node.mode&ext4ModeTypeMask == ext4ModeReg {
		sizeHi := uint64(binary.LittleEndian.Uint32(raw[0x6C:0x70]))
		node.size = sizeLo | (sizeHi << 32)
	} else {
		node.size = sizeLo
	}
	return node, nil
}

func (fs *Ext4) resolve(p string, depth int) (uint32, error) {
	if depth > 16 {
		return 0, fmt.Errorf("ext4: too many symlinks resolving %q", p)
	}
	clean := path.Clean("/" + strings.ReplaceAll(p, "\\", "/"))
	if clean == "/" {
		return ext4RootInode, nil
	}
	parts := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	cur := uint32(ext4RootInode)
	for i, part := range parts {
		next, err := fs.lookupInDir(cur, part)
		if err != nil {
			return 0, fmt.Errorf("ext4: %q (at %q): %w", p, part, err)
		}
		node, err := fs.readInode(next)
		if err != nil {
			return 0, err
		}
		if node.mode&ext4ModeTypeMask == ext4ModeSymlink {
			target, err := fs.readSymlink(node)
			if err != nil {
				return 0, err
			}
			var joined string
			if strings.HasPrefix(target, "/") {
				joined = target
			} else {
				base := "/" + strings.Join(parts[:i], "/")
				joined = path.Join(base, target)
			}
			if i+1 < len(parts) {
				joined = path.Join(joined, strings.Join(parts[i+1:], "/"))
			}
			return fs.resolve(joined, depth+1)
		}
		cur = next
	}
	return cur, nil
}

func (fs *Ext4) readSymlink(node ext4Inode) (string, error) {
	if node.size <= uint64(len(node.block)) && node.blocks == 0 {
		return string(node.block[:node.size]), nil
	}
	var b strings.Builder
	if _, err := fs.copyInodeData(node, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}

func (fs *Ext4) lookupInDir(dirIno uint32, name string) (uint32, error) {
	node, err := fs.readInode(dirIno)
	if err != nil {
		return 0, err
	}
	if node.mode&ext4ModeTypeMask != ext4ModeDir {
		return 0, fmt.Errorf("inode %d is not a directory", dirIno)
	}
	var buf strings.Builder
	buf.Grow(int(node.size))
	if _, err := fs.copyInodeData(node, &buf); err != nil {
		return 0, err
	}
	data := []byte(buf.String())
	bs := int(fs.blockSize)
	for blockOff := 0; blockOff < len(data); blockOff += bs {
		end := min(blockOff+bs, len(data))
		for off := blockOff; off+8 <= end; {
			ino := binary.LittleEndian.Uint32(data[off : off+4])
			recLen := int(binary.LittleEndian.Uint16(data[off+4 : off+6]))
			nameLen := int(data[off+6])
			if recLen < 8 || off+recLen > end {
				break
			}
			if ino != 0 && nameLen > 0 && off+8+nameLen <= off+recLen {
				if string(data[off+8:off+8+nameLen]) == name {
					return ino, nil
				}
			}
			off += recLen
		}
	}
	return 0, fmt.Errorf("entry %q not found", name)
}

func (fs *Ext4) copyInodeData(node ext4Inode, dst io.Writer) (int64, error) {
	if node.size == 0 {
		return 0, nil
	}
	if node.flags&ext4ExtentsFlag != 0 {
		var extents []ext4Extent
		if err := fs.collectExtents(node.block[:], 0, &extents); err != nil {
			return 0, err
		}
		sort.Slice(extents, func(i, j int) bool { return extents[i].logical < extents[j].logical })
		return fs.copyFromExtents(extents, node.size, dst)
	}
	return fs.copyFromBlockMap(node, dst)
}

func (fs *Ext4) collectExtents(buf []byte, depthGuard int, out *[]ext4Extent) error {
	if depthGuard > 8 || len(buf) < 12 {
		return errors.New("ext4: invalid extent node")
	}
	magic := binary.LittleEndian.Uint16(buf[0:2])
	if magic != ext4ExtentMagic {
		return fmt.Errorf("ext4: unexpected extent magic 0x%04x", magic)
	}
	entries := int(binary.LittleEndian.Uint16(buf[2:4]))
	depth := binary.LittleEndian.Uint16(buf[6:8])
	if 12+entries*12 > len(buf) {
		return errors.New("ext4: extent entries exceed node size")
	}
	if depth == 0 {
		for i := range entries {
			e := buf[12+i*12 : 24+i*12]
			logical := binary.LittleEndian.Uint32(e[0:4])
			rawLen := binary.LittleEndian.Uint16(e[4:6])
			startHi := uint64(binary.LittleEndian.Uint16(e[6:8]))
			startLo := uint64(binary.LittleEndian.Uint32(e[8:12]))
			uninit := rawLen > 32768
			length := uint32(rawLen)
			if uninit {
				length = uint32(rawLen - 32768)
			}
			*out = append(*out, ext4Extent{
				logical: logical,
				length:  length,
				start:   startLo | (startHi << 32),
				uninit:  uninit,
			})
		}
		return nil
	}
	child := make([]byte, fs.blockSize)
	for i := range entries {
		e := buf[12+i*12 : 24+i*12]
		leafLo := uint64(binary.LittleEndian.Uint32(e[4:8]))
		leafHi := uint64(binary.LittleEndian.Uint16(e[8:10]))
		leaf := leafLo | (leafHi << 32)
		if _, err := fs.r.ReadAt(child, int64(leaf*fs.blockSize)); err != nil {
			return fmt.Errorf("ext4: read extent index block %d: %w", leaf, err)
		}
		if err := fs.collectExtents(child, depthGuard+1, out); err != nil {
			return err
		}
	}
	return nil
}

func (fs *Ext4) copyFromExtents(extents []ext4Extent, fileSize uint64, dst io.Writer) (int64, error) {
	totalBlocks := (fileSize + fs.blockSize - 1) / fs.blockSize
	remaining := fileSize
	var written int64
	buf := make([]byte, min(fs.blockSize*64, uint64(256*1024)))
	zeros := make([]byte, fs.blockSize)

	writeZeros := func(blocks uint64) error {
		for range blocks {
			if remaining == 0 {
				return nil
			}
			n := min(remaining, fs.blockSize)
			w, err := dst.Write(zeros[:n])
			written += int64(w)
			if err != nil {
				return err
			}
			remaining -= n
		}
		return nil
	}

	var cur uint64
	for _, ex := range extents {
		if cur >= totalBlocks || remaining == 0 {
			break
		}
		startLogical := uint64(ex.logical)
		if startLogical > cur {
			if err := writeZeros(min(startLogical, totalBlocks) - cur); err != nil {
				return written, err
			}
			cur = min(startLogical, totalBlocks)
		}
		if startLogical+uint64(ex.length) <= cur {
			continue
		}
		skip := cur - startLogical
		count := min(uint64(ex.length)-skip, totalBlocks-cur)
		if ex.uninit {
			if err := writeZeros(count); err != nil {
				return written, err
			}
		} else {
			physOff := int64((ex.start + skip) * fs.blockSize)
			want := min(count*fs.blockSize, remaining)
			for want > 0 {
				chunk := min(want, uint64(len(buf)))
				if _, err := fs.r.ReadAt(buf[:chunk], physOff); err != nil {
					return written, fmt.Errorf("ext4: read extent data at %d: %w", physOff, err)
				}
				w, err := dst.Write(buf[:chunk])
				written += int64(w)
				if err != nil {
					return written, err
				}
				physOff += int64(chunk)
				want -= chunk
				remaining -= chunk
			}
		}
		cur += count
	}
	if cur < totalBlocks && remaining > 0 {
		if err := writeZeros(totalBlocks - cur); err != nil {
			return written, err
		}
	}
	return written, nil
}

func (fs *Ext4) copyFromBlockMap(node ext4Inode, dst io.Writer) (int64, error) {
	totalBlocks := (node.size + fs.blockSize - 1) / fs.blockSize
	ptrsPerBlock := fs.blockSize / 4
	remaining := node.size
	var written int64
	blkBuf := make([]byte, fs.blockSize)
	zeros := make([]byte, fs.blockSize)

	readPtr := func(blockNum uint64, index uint64) (uint64, error) {
		if blockNum == 0 {
			return 0, nil
		}
		var b [4]byte
		off := int64(blockNum*fs.blockSize + index*4)
		if _, err := fs.r.ReadAt(b[:], off); err != nil {
			return 0, err
		}
		return uint64(binary.LittleEndian.Uint32(b[:])), nil
	}

	direct := func(i int) uint64 {
		return uint64(binary.LittleEndian.Uint32(node.block[i*4 : i*4+4]))
	}

	for l := uint64(0); l < totalBlocks && remaining > 0; l++ {
		var phys uint64
		var err error
		switch {
		case l < 12:
			phys = direct(int(l))
		case l < 12+ptrsPerBlock:
			phys, err = readPtr(direct(12), l-12)
		case l < 12+ptrsPerBlock+ptrsPerBlock*ptrsPerBlock:
			idx := l - 12 - ptrsPerBlock
			var mid uint64
			mid, err = readPtr(direct(13), idx/ptrsPerBlock)
			if err == nil {
				phys, err = readPtr(mid, idx%ptrsPerBlock)
			}
		default:
			idx := l - 12 - ptrsPerBlock - ptrsPerBlock*ptrsPerBlock
			var l1, l2 uint64
			l1, err = readPtr(direct(14), idx/(ptrsPerBlock*ptrsPerBlock))
			if err == nil {
				rem := idx % (ptrsPerBlock * ptrsPerBlock)
				l2, err = readPtr(l1, rem/ptrsPerBlock)
				if err == nil {
					phys, err = readPtr(l2, rem%ptrsPerBlock)
				}
			}
		}
		if err != nil {
			return written, fmt.Errorf("ext4: resolve logical block %d: %w", l, err)
		}
		n := min(remaining, fs.blockSize)
		if phys == 0 {
			w, werr := dst.Write(zeros[:n])
			written += int64(w)
			if werr != nil {
				return written, werr
			}
		} else {
			if _, rerr := fs.r.ReadAt(blkBuf[:n], int64(phys*fs.blockSize)); rerr != nil {
				return written, fmt.Errorf("ext4: read data block %d: %w", phys, rerr)
			}
			w, werr := dst.Write(blkBuf[:n])
			written += int64(w)
			if werr != nil {
				return written, werr
			}
		}
		remaining -= n
	}
	return written, nil
}
