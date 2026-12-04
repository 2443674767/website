package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildGLBLargeTriangleGrid(t *testing.T) {
	// 500 x 500 square tiles, two triangles per tile, no shared vertices.
	const tiles = 500
	const count = tiles * tiles * 6
	const binBytes = count * 12
	data := catalogGLB(t, false, func(doc map[string]any) {
		doc["buffers"] = []any{map[string]any{"byteLength": binBytes}}
		doc["bufferViews"] = []any{map[string]any{"buffer": 0, "byteLength": binBytes}}
		doc["accessors"] = []any{map[string]any{"bufferView": 0, "componentType": 5126, "type": "VEC3", "count": count, "min": []int{0, 0, 0}, "max": []int{tiles, 0, tiles}}}
	}, make([]byte, binBytes-44))
	pos := data[len(data)-binBytes:]
	corners := [6][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 0}, {0, 1}, {1, 1}}
	for z := 0; z < tiles; z++ {
		for x := 0; x < tiles; x++ {
			for _, c := range corners {
				binary.LittleEndian.PutUint32(pos, math.Float32bits(float32(x+c[0])))
				binary.LittleEndian.PutUint32(pos[4:], 0)
				binary.LittleEndian.PutUint32(pos[8:], math.Float32bits(float32(z+c[1])))
				pos = pos[12:]
			}
		}
	}
	got, err := validateBuildGLB(data)
	if err != nil || got != [3]float64{1000, 0, 500} {
		t.Fatalf("grid bounds = %v, %v", got, err)
	}
}

type readCountingGLBFile struct {
	*os.File
	bytesRead   int
	largestRead int
}

func (f *readCountingGLBFile) ReadAt(b []byte, off int64) (int, error) {
	f.largestRead = max(f.largestRead, len(b))
	n, err := f.File.ReadAt(b, off)
	f.bytesRead += n
	return n, err
}

func (f *readCountingGLBFile) Read(b []byte) (int, error) {
	f.largestRead = max(f.largestRead, len(b))
	n, err := f.File.Read(b)
	f.bytesRead += n
	return n, err
}

func paddedBuildGLBHeader(t *testing.T, size int) []byte {
	t.Helper()
	// A same-width placeholder keeps the JSON chunk length stable as the
	// declared BIN length is replaced with the size of the sparse file.
	binSize := size
	makeHeader := func() []byte {
		return catalogGLB(t, true, func(doc map[string]any) {
			doc["buffers"] = []any{map[string]any{"byteLength": binSize}}
			doc["bufferViews"] = append(doc["bufferViews"].([]any), map[string]any{"buffer": 0, "byteOffset": 44, "byteLength": binSize - 44})
		})
	}
	header := makeHeader()
	binOffset := len(header) - 44
	binSize = size - binOffset
	header = makeHeader()
	binary.LittleEndian.PutUint32(header[8:], uint32(size))
	binary.LittleEndian.PutUint32(header[binOffset-8:], uint32(binSize))
	return header
}

func TestBuildGLBFileSizeBoundary(t *testing.T) {
	const size = 500_000_000
	header := paddedBuildGLBHeader(t, size)
	f, err := os.Create(filepath.Join(t.TempDir(), "limit.glb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if _, err := f.Write(header); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	reader := &readCountingGLBFile{File: f}
	got, err := validateBuildGLBFile(reader, size)
	if err != nil || got != [3]float64{4, 3, 4} {
		t.Fatalf("500 MB model bounds = %v, %v", got, err)
	}
	if reader.bytesRead > 1<<20 || reader.largestRead > 1<<20 {
		t.Fatalf("unreferenced BIN data was loaded: total %d, largest read %d", reader.bytesRead, reader.largestRead)
	}
	reader.bytesRead = 0
	if err := f.Truncate(size + 1); err != nil {
		t.Fatal(err)
	}
	if _, err := validateBuildGLBFile(reader, size+1); err == nil || reader.bytesRead != 0 {
		t.Fatalf("oversize input reached parser: err %v, read %d", err, reader.bytesRead)
	}
	if err := f.Truncate(int64(len(header))); err != nil {
		t.Fatal(err)
	}
	if _, err := validateBuildGLBFile(reader, size); err == nil {
		t.Fatal("truncated upload accepted")
	}
}

func TestBuildGLBSeparateSceneDrawCounts(t *testing.T) {
	// A modest mesh reused through two scenes can still represent many draw calls.
	data := catalogGLB(t, false, func(doc map[string]any) {
		nodes := make([]any, 1025)
		roots := make([]int, len(nodes))
		for i := range nodes {
			nodes[i] = map[string]any{"mesh": 0}
			roots[i] = i
		}
		doc["nodes"] = nodes
		doc["scenes"] = []any{map[string]any{"nodes": roots}, map[string]any{"nodes": roots}}
		mesh := doc["meshes"].([]any)[0].(map[string]any)
		prims := make([]any, 16)
		for i := range prims {
			prims[i] = mesh["primitives"].([]any)[0]
		}
		mesh["primitives"] = prims
	})
	if _, err := validateBuildGLB(data); err != nil {
		t.Fatalf("alternate scenes sharing geometry: %v", err)
	}
}

func TestBuildGLBReportsExpandedDrawCount(t *testing.T) {
	data := catalogGLB(t, false, func(doc map[string]any) {
		nodes := make([]any, 2050)
		roots := make([]int, len(nodes))
		for i := range nodes {
			nodes[i] = map[string]any{"mesh": 0}
			roots[i] = i
		}
		doc["nodes"] = nodes
		doc["scenes"] = []any{map[string]any{"nodes": roots}}
		mesh := doc["meshes"].([]any)[0].(map[string]any)
		prims := make([]any, 16)
		for i := range prims {
			prims[i] = mesh["primitives"].([]any)[0]
		}
		mesh["primitives"] = prims
	})
	_, err := validateBuildGLB(data)
	if err == nil || !strings.Contains(err.Error(), "场景绘制批次") || !strings.Contains(err.Error(), "32800") || !strings.Contains(err.Error(), "32768") {
		t.Fatalf("missing expanded draw count and limit: %v", err)
	}
}

func TestBuildGLBDenseInterleavedAttributesShareBuffer(t *testing.T) {
	const count = 3_000_000
	const stride = 48
	const binSize = count * stride
	header := catalogGLB(t, false, func(doc map[string]any) {
		doc["buffers"] = []any{map[string]any{"byteLength": binSize}}
		doc["bufferViews"] = []any{map[string]any{"buffer": 0, "byteLength": binSize, "byteStride": stride}}
		var accessors []any
		for i, format := range []string{"VEC3", "VEC3", "VEC2", "VEC4"} {
			accessors = append(accessors, map[string]any{"bufferView": 0, "byteOffset": []int{0, 12, 24, 32}[i], "componentType": 5126, "type": format, "count": count})
		}
		doc["accessors"] = accessors
		doc["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)["attributes"] = map[string]any{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2, "COLOR_0": 3}
	})
	start := len(header) - 44
	header = header[:start]
	size := start + binSize
	binary.LittleEndian.PutUint32(header[8:], uint32(size))
	binary.LittleEndian.PutUint32(header[start-8:], binSize)
	f, err := os.Create(filepath.Join(t.TempDir(), "attributes.glb"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if _, err := f.Write(header); err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(int64(size)); err != nil {
		t.Fatal(err)
	}
	var one [4]byte
	binary.LittleEndian.PutUint32(one[:], math.Float32bits(1))
	if _, err := f.WriteAt(one[:], int64(start)); err != nil {
		t.Fatal(err)
	}
	reader := &readCountingGLBFile{File: f}
	got, err := validateBuildGLBFile(reader, int64(size))
	if err != nil || got != [3]float64{2, 0, 0} {
		t.Fatalf("144 MB interleaved model bounds = %v, %v", got, err)
	}
	if reader.bytesRead > 3*binSize || reader.largestRead > 1<<20 {
		t.Fatalf("interleaved data reread per attribute: %d bytes; largest read %d", reader.bytesRead, reader.largestRead)
	}
}

func TestBuildGLBDistinctInterleavedLayoutsAreCharged(t *testing.T) {
	// All ranges alias the same 144 MB view. Different element counts require
	// distinct Three.js InterleavedBuffers even when their stride starts match.
	const size = 144_000_000
	view := 0
	doc := buildDocument{
		bin:         io.NewSectionReader(bytes.NewReader(nil), 0, size),
		BufferViews: []buildBufferView{{Buffer: &view, ByteLength: size, ByteStride: 48}},
	}
	for i := 0; i < 4; i++ {
		doc.Accessors = append(doc.Accessors, buildAccessor{BufferView: &view, ComponentType: 5123, Count: 3_000_000 - i, Type: "VEC2"})
	}
	if err := doc.checkStorage(); err == nil || !strings.Contains(err.Error(), "575999712") || !strings.Contains(err.Error(), "500000000") {
		t.Fatalf("overlapping independent layouts were not charged separately: %v", err)
	}
}

func TestBuildGLBValidatesEveryInterleavedFloatAttribute(t *testing.T) {
	view := 0
	data := make([]byte, 24)
	binary.LittleEndian.PutUint32(data[20:], math.Float32bits(float32(math.Inf(1))))
	doc := buildDocument{
		bin:         io.NewSectionReader(bytes.NewReader(data), 0, 24),
		BufferViews: []buildBufferView{{Buffer: &view, ByteLength: 24, ByteStride: 24}},
		Accessors: []buildAccessor{
			{BufferView: &view, ComponentType: 5126, Count: 1, Type: "VEC3"},
			{BufferView: &view, ByteOffset: 12, ComponentType: 5126, Count: 1, Type: "VEC3"},
		},
	}
	if err := doc.checkStorage(); err != errBuildGLB {
		t.Fatalf("accepted nonfinite shared-buffer component: %v", err)
	}
}

func TestBuildGLBAlternateScenesWithSeparateMeshes(t *testing.T) {
	data := catalogGLB(t, true, func(doc map[string]any) {
		prim := doc["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0]
		prims := make([]any, 17_000)
		for i := range prims {
			prims[i] = prim
		}
		mesh := map[string]any{"primitives": prims}
		doc["meshes"] = []any{mesh, mesh}
		doc["scenes"] = []any{map[string]any{"nodes": []int{0}}, map[string]any{"nodes": []int{1}}}
		doc["nodes"] = []any{map[string]any{"mesh": 0}, map[string]any{"mesh": 1}}
	})
	if _, err := validateBuildGLB(data); err != nil {
		t.Fatalf("separate render budgets for alternate meshes: %v", err)
	}
}
