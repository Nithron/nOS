package hash

import (
	"bytes"
	"errors"
	"io"
	"math/rand"
	"reflect"
	"runtime"
	"strconv"
	"testing"
)

// referencePlan is ComputeDeltaPlanFromReader as it was before pre-v1 #72
// (the whole file in memory): the streaming one must give the same plans.
func referencePlan(r io.Reader, localSize int64, remoteBlocks *BlockHashes, blockSize int) (*DeltaPlan, error) {
	if blockSize <= 0 {
		blockSize = DefaultBlockSize
	}

	// Build a map of weak hash -> block indices
	weakMap := make(map[uint32][]int)
	for i, b := range remoteBlocks.Blocks {
		weakMap[b.WeakHash] = append(weakMap[b.WeakHash], i)
	}

	plan := &DeltaPlan{
		TotalBytes: localSize,
	}

	// Read the entire file (for simplicity - production would stream)
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	if len(data) == 0 {
		return plan, nil
	}

	// Find matching blocks. The weak hash rolls one byte at a time (Adler-32,
	// the same value adler32.Checksum gives the server); the strong hash is
	// computed only when the weak one matches. (It was recomputed from
	// scratch at every offset, and each remote block could be reused only
	// once, so repeated content was sent again.)
	var pendingData []byte
	pos := 0
	var win adlerWindow
	haveWin := false
	if len(data) >= blockSize {
		win = newAdlerWindow(data[:blockSize])
		haveWin = true
	}

	// The remote file's last block is usually shorter than blockSize and
	// can only match at one place: where it would end the new file.
	var tail *BlockHash
	if n := len(remoteBlocks.Blocks); n > 0 && remoteBlocks.Blocks[n-1].Size < blockSize {
		tail = &remoteBlocks.Blocks[n-1]
	}

	for pos < len(data) {
		if tail != nil && len(data)-pos == tail.Size && BytesHash(data[pos:]) == tail.StrongHash {
			if len(pendingData) > 0 {
				plan.Operations = append(plan.Operations, DeltaOp{Type: "data", Size: len(pendingData), Data: pendingData})
				pendingData = nil
			}
			plan.Operations = append(plan.Operations, DeltaOp{Type: "copy", Offset: tail.Offset, Size: tail.Size, BlockIndex: tail.Index})
			plan.SavedBytes += int64(tail.Size)
			break
		}
		if haveWin {
			if indices, ok := weakMap[win.sum()]; ok {
				blockData := data[pos : pos+blockSize]
				strongHash := BytesHash(blockData)
				matched := -1
				for _, idx := range indices {
					if remoteBlocks.Blocks[idx].StrongHash == strongHash {
						matched = idx
						break
					}
				}
				if matched >= 0 {
					if len(pendingData) > 0 {
						plan.Operations = append(plan.Operations, DeltaOp{Type: "data", Size: len(pendingData), Data: pendingData})
						pendingData = nil
					}
					plan.Operations = append(plan.Operations, DeltaOp{
						Type:       "copy",
						Offset:     remoteBlocks.Blocks[matched].Offset,
						Size:       blockSize,
						BlockIndex: matched,
					})
					plan.SavedBytes += int64(blockSize)
					pos += blockSize
					haveWin = pos+blockSize <= len(data)
					if haveWin {
						win = newAdlerWindow(data[pos : pos+blockSize])
					}
					continue
				}
			}
		}

		// No match here: this byte is new data; the window moves one byte.
		pendingData = append(pendingData, data[pos])
		if haveWin && pos+blockSize < len(data) {
			win.roll(data[pos], data[pos+blockSize])
		} else {
			haveWin = false
		}
		pos++
	}

	// Emit any remaining pending data
	if len(pendingData) > 0 {
		plan.Operations = append(plan.Operations, DeltaOp{
			Type: "data",
			Size: len(pendingData),
			Data: pendingData,
		})
	}

	return plan, nil
}

// remoteOf is the block hashes the server would give for content.
func remoteOf(t *testing.T, content []byte, blockSize int) *BlockHashes {
	t.Helper()
	b, err := ComputeBlockHashesFromReader(bytes.NewReader(content), int64(len(content)), blockSize)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// rebuild applies a plan to the remote content, as the server does.
func rebuild(remote []byte, plan *DeltaPlan) []byte {
	var out []byte
	for _, op := range plan.Operations {
		if op.Type == "copy" {
			out = append(out, remote[op.Offset:op.Offset+int64(op.Size)]...)
		} else {
			out = append(out, op.Data...)
		}
	}
	return out
}

// The streaming plan is the plan the whole-file one made, for edits of every
// kind: insertions, deletions, changed bytes, repeated blocks, a short last
// block, empty and tiny files (pre-v1 #72).
func TestStreamingPlanEqualsTheWholeFilePlan(t *testing.T) {
	rng := rand.New(rand.NewSource(72))
	const bs = 64
	for i := 0; i < 400; i++ {
		remote := make([]byte, rng.Intn(20*bs))
		rng.Read(remote)
		if i%7 == 0 && len(remote) > 2*bs { // repeated content
			copy(remote[bs:2*bs], remote[:bs])
		}
		local := append([]byte(nil), remote...)
		for edits := rng.Intn(4); edits > 0; edits-- {
			p := 0
			if len(local) > 0 {
				p = rng.Intn(len(local) + 1)
			}
			switch rng.Intn(4) {
			case 0: // insert
				ins := make([]byte, rng.Intn(bs*2)+1)
				rng.Read(ins)
				local = append(local[:p], append(ins, local[p:]...)...)
			case 1: // delete
				if p < len(local) {
					end := min(len(local), p+rng.Intn(bs*2)+1)
					local = append(local[:p], local[end:]...)
				}
			case 2: // change a byte
				if p < len(local) {
					local[p] ^= 0xff
				}
			case 3: // a remote block again
				if len(remote) >= bs {
					local = append(local[:p], append(append([]byte(nil), remote[:bs]...), local[p:]...)...)
				}
			}
		}
		rb := remoteOf(t, remote, bs)
		want, err := referencePlan(bytes.NewReader(local), int64(len(local)), rb, bs)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ComputeDeltaPlanFromReader(bytes.NewReader(local), int64(len(local)), rb, bs)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("case %d (%d -> %d bytes): plans differ\ngot  %+v\nwant %+v", i, len(remote), len(local), summary(got), summary(want))
		}
		if !bytes.Equal(rebuild(remote, got), local) {
			t.Fatalf("case %d: the plan doesn't rebuild the file", i)
		}
	}
}

func summary(p *DeltaPlan) []string {
	var out []string
	for _, op := range p.Operations {
		if op.Type == "copy" {
			out = append(out, "copy@"+itoa(int(op.Offset))+"+"+itoa(op.Size))
		} else {
			out = append(out, "data+"+itoa(op.Size))
		}
	}
	return out
}

func itoa(n int) string { return strconv.Itoa(n) }

// A large file is planned without being read into memory: 256 MiB of blocks
// the server has, with memory bounded by a few blocks (it read the whole
// file, then went byte by byte).
func TestStreamingPlanDoesNotHoldTheFile(t *testing.T) {
	const bs = 64 << 10
	const size = 256 << 20
	block := bytes.Repeat([]byte{7}, bs)
	rb := remoteOf(t, block, bs)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	plan, err := ComputeDeltaPlanFromReader(io.LimitReader(repeatReader(7), size), size, rb, bs)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if plan.SavedBytes != size {
		t.Fatalf("saved %d of %d", plan.SavedBytes, size)
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 64<<20 {
		t.Fatalf("allocated %d MiB to plan a %d MiB file", grew>>20, size>>20)
	}
}

type repeatReader byte

func (r repeatReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r)
	}
	return len(p), nil
}

// With a cap, planning stops as soon as the new data passes it, instead of
// gathering all of it first.
func TestDeltaPlanStopsAtTheNewDataCap(t *testing.T) {
	const bs = 64
	remote := bytes.Repeat([]byte{1}, 4*bs)
	local := make([]byte, 100*bs)
	rand.New(rand.NewSource(1)).Read(local)
	_, err := ComputeDeltaPlanLimited(bytes.NewReader(local), int64(len(local)), remoteOf(t, remote, bs), bs, 10*bs)
	if !errors.Is(err, ErrTooMuchNewData) {
		t.Fatalf("err %v, want ErrTooMuchNewData", err)
	}
}
