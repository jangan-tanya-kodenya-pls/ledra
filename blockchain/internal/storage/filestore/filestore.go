// Package filestore is a Bitcoin-style flat-file BlockStore: blocks are appended to
// nc00000.dat, nc00001.dat, ... (like blk00000.dat), each record framed as
// [4-byte magic][4-byte little-endian length][JSON block]. The genesis block,
// written first by Chain.Init, therefore always lives at the start of nc00000.dat.
package filestore

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"golang-blockchain/internal/blockchain"
)

var _ blockchain.BlockStore = (*Store)(nil)

// Magic marks the start of every block record (ASCII "NCHN").
var Magic = [4]byte{'N', 'C', 'H', 'N'}

// DefaultMaxFileSize mirrors Bitcoin's 128 MiB blk*.dat limit.
const DefaultMaxFileSize = 128 << 20

const headerSize = 8

type location struct {
	file   int
	offset int64 // offset of the record payload (after the header)
	size   uint32
}

// Store is an append-only flat-file BlockStore.
type Store struct {
	mu          sync.RWMutex
	dir         string
	maxFileSize int64
	index       []location // index[height] -> record location
	curFile     int
	curSize     int64
}

// FileName returns the data file name for file number n, e.g. nc00000.dat.
func FileName(n int) string { return fmt.Sprintf("nc%05d.dat", n) }

// Open opens (or creates) the block files in dir and rebuilds the height index by scanning them.
// maxFileSize <= 0 uses DefaultMaxFileSize.
// shortcut: index is rebuilt by a full scan on every start (Bitcoin keeps it in LevelDB); add a persisted index if startup gets slow.
func Open(dir string, maxFileSize int64) (*Store, error) {
	if maxFileSize <= 0 {
		maxFileSize = DefaultMaxFileSize
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create blocks dir: %w", err)
	}
	s := &Store{dir: dir, maxFileSize: maxFileSize}
	for n := 0; ; n++ {
		size, err := s.scanFile(n)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return nil, err
		}
		s.curFile, s.curSize = n, size
	}
	return s, nil
}

// scanFile indexes every complete record in file n and returns the valid size.
// Only a record cut short by EOF in the newest file (crash mid-write) is truncated;
// any other damage (bad magic, undecodable or out-of-order block) refuses to open.
func (s *Store) scanFile(n int) (int64, error) {
	path := filepath.Join(s.dir, FileName(n))
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	var off int64
	hdr := make([]byte, headerSize)
	for {
		if _, err := io.ReadFull(f, hdr); err != nil {
			if errors.Is(err, io.EOF) {
				return off, nil
			}
			return off, s.truncateTorn(f, n, off, err)
		}
		if !bytes.Equal(hdr[:4], Magic[:]) {
			return 0, corrupt(n, off, errors.New("bad magic"))
		}
		size := binary.LittleEndian.Uint32(hdr[4:])
		raw := make([]byte, size)
		if _, err := io.ReadFull(f, raw); err != nil {
			return off, s.truncateTorn(f, n, off, err)
		}
		var blk blockchain.Block
		if err := json.Unmarshal(raw, &blk); err != nil {
			return 0, corrupt(n, off, err)
		}
		if blk.Height != uint64(len(s.index)) {
			return 0, corrupt(n, off, fmt.Errorf("block height %d, want %d", blk.Height, len(s.index)))
		}
		s.index = append(s.index, location{file: n, offset: off + headerSize, size: size})
		off += headerSize + int64(size)
	}
}

func corrupt(n int, off int64, cause error) error {
	return fmt.Errorf("%s corrupt at offset %d (restore the block files or resync from peers): %w", FileName(n), off, cause)
}

// truncateTorn drops a record cut short by EOF, but only in the newest file; anything else is corruption.
func (s *Store) truncateTorn(f *os.File, n int, off int64, cause error) error {
	if !errors.Is(cause, io.ErrUnexpectedEOF) {
		return fmt.Errorf("read %s at offset %d: %w", FileName(n), off, cause)
	}
	if _, err := os.Stat(filepath.Join(s.dir, FileName(n+1))); err == nil {
		return corrupt(n, off, cause)
	}
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("stat %s: %w", FileName(n), err)
	}
	slog.Warn("block file: truncating incomplete trailing record",
		slog.String("file", FileName(n)), slog.Int64("offset", off), slog.Int64("dropped_bytes", info.Size()-off))
	if err := f.Truncate(off); err != nil {
		return fmt.Errorf("truncate torn record in %s: %w", FileName(n), err)
	}
	return nil
}

// Append writes block to the current file (rolling to the next file when full) and fsyncs it.
func (s *Store) Append(ctx context.Context, block blockchain.Block) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	block.Normalize()
	raw, err := json.Marshal(block)
	if err != nil {
		return fmt.Errorf("marshal block %d: %w", block.Height, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if want := uint64(len(s.index)); block.Height != want {
		return fmt.Errorf("%w: got %d want %d", blockchain.ErrInvalidHeight, block.Height, want)
	}

	recSize := int64(headerSize + len(raw))
	file, off := s.curFile, s.curSize
	if off > 0 && off+recSize > s.maxFileSize {
		file, off = file+1, 0
	}

	rec := make([]byte, headerSize, recSize)
	copy(rec, Magic[:])
	binary.LittleEndian.PutUint32(rec[4:], uint32(len(raw)))
	rec = append(rec, raw...)

	f, err := os.OpenFile(filepath.Join(s.dir, FileName(file)), os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open %s: %w", FileName(file), err)
	}
	defer f.Close()
	if _, err := f.WriteAt(rec, off); err != nil {
		return fmt.Errorf("write block %d: %w", block.Height, err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("sync block %d: %w", block.Height, err)
	}

	s.index = append(s.index, location{file: file, offset: off + headerSize, size: uint32(len(raw))})
	s.curFile, s.curSize = file, off+recSize
	return nil
}

// Head returns the highest stored block, or (Block{}, false, nil) if the store is empty.
func (s *Store) Head(ctx context.Context) (blockchain.Block, bool, error) {
	if err := ctx.Err(); err != nil {
		return blockchain.Block{}, false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.index) == 0 {
		return blockchain.Block{}, false, nil
	}
	blk, err := s.read(s.index[len(s.index)-1])
	return blk, err == nil, err
}

// GetByHeight returns the block stored at height.
func (s *Store) GetByHeight(ctx context.Context, height uint64) (blockchain.Block, error) {
	if err := ctx.Err(); err != nil {
		return blockchain.Block{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if height >= uint64(len(s.index)) {
		return blockchain.Block{}, fmt.Errorf("%w: height %d", blockchain.ErrBlockNotFound, height)
	}
	return s.read(s.index[height])
}

// Range returns up to limit blocks starting at from (inclusive).
func (s *Store) Range(ctx context.Context, from uint64, limit int) ([]blockchain.Block, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	total := uint64(len(s.index))
	if limit <= 0 || from >= total {
		return []blockchain.Block{}, nil
	}
	end := min(from+uint64(limit), total)
	out := make([]blockchain.Block, 0, end-from)
	for h := from; h < end; h++ {
		blk, err := s.read(s.index[h])
		if err != nil {
			return nil, fmt.Errorf("read height %d: %w", h, err)
		}
		out = append(out, blk)
	}
	return out, nil
}

func (s *Store) read(loc location) (blockchain.Block, error) {
	f, err := os.Open(filepath.Join(s.dir, FileName(loc.file)))
	if err != nil {
		return blockchain.Block{}, fmt.Errorf("open %s: %w", FileName(loc.file), err)
	}
	defer f.Close()
	raw := make([]byte, loc.size)
	if _, err := f.ReadAt(raw, loc.offset); err != nil {
		return blockchain.Block{}, fmt.Errorf("read %s@%d: %w", FileName(loc.file), loc.offset, err)
	}
	var blk blockchain.Block
	if err := json.Unmarshal(raw, &blk); err != nil {
		return blockchain.Block{}, fmt.Errorf("unmarshal block: %w", err)
	}
	blk.Normalize()
	return blk, nil
}
