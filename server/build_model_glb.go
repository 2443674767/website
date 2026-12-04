package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"math/bits"
	"mime/multipart"
	"strings"
)

var (
	errBuildGLB    = errors.New("GLB 场景或几何数据无效")
	errBuildStatic = errors.New("请使用无扩展的静态三角网格，并将资源嵌入 GLB")
)

const (
	// One POSITION requires three floats. Even 8-bit indices take three bytes
	// per triangle. Shared accessors and mesh instances are charged cumulatively.
	maxBuildVertices      = maxBuildModelBytes / 12
	maxBuildTriangles     = maxBuildModelBytes / 3
	maxBuildDraws         = 32768
	maxBuildTexturePixels = 128 << 20
	maxBuildJSONBytes     = 16 << 20
)

func buildLimitError(metric string, actual, limit int64) error {
	return fmt.Errorf("%s为 %d，上限为 %d", metric, actual, limit)
}

type buildArrayLimit struct {
	metric string
	count  int
}

// Check declared collections before unmarshalling them into Go slices.
var buildCollectionLimits = map[string]buildArrayLimit{
	"nodes": {"节点数量", 32768}, "meshes": {"网格数量", 8192},
	"accessors": {"访问器数量", 65536}, "bufferViews": {"缓冲视图数量", 65536},
	"materials": {"材质数量", 8192}, "scenes": {"场景数量", 128},
	"images": {"嵌入图片数量", 2048}, "textures": {"纹理数量", 4096},
	"samplers": {"采样器数量", 4096}, "buffers": {"内嵌缓冲区数量", 1},
}

type buildGeometryCount struct{ vertices, triangles, draws int64 }

func (c *buildGeometryCount) add(v buildGeometryCount) {
	c.vertices += v.vertices
	c.triangles += v.triangles
	c.draws += v.draws
}

func (c buildGeometryCount) check(scope string) error {
	switch {
	case c.draws > maxBuildDraws:
		return buildLimitError(scope+"绘制批次", c.draws, maxBuildDraws)
	case c.vertices > maxBuildVertices:
		return buildLimitError(scope+"顶点数", c.vertices, maxBuildVertices)
	case c.triangles > maxBuildTriangles:
		return buildLimitError(scope+"三角面数", c.triangles, maxBuildTriangles)
	default:
		return nil
	}
}

type buildMesh struct {
	Primitives    []buildPrimitive
	cost          buildGeometryCount
	positionBytes int64
}

type buildBufferView struct {
	Buffer                             *int
	ByteOffset, ByteLength, ByteStride int
}
type buildAccessor struct {
	BufferView                       *int
	ComponentType, Count, ByteOffset int
	Type                             string
	Min, Max                         []float64
	Normalized                       bool
	// Validated offsets into the binary chunk.
	start, stride, elementSize int
}
type buildPrimitive struct {
	Attributes              map[string]int
	Indices, Mode, Material *int
	// Marks the vertices actually referenced by an indexed primitive.
	referenced []uint64
}
type buildNode struct {
	Mesh                                 *int
	Children                             []int
	Matrix, Scale, Rotation, Translation []float64
}
type buildTextureRef struct{ Index *int }
type buildMaterial struct {
	NormalTexture, OcclusionTexture, EmissiveTexture *buildTextureRef
	PBRMetallicRoughness                             struct{ BaseColorTexture, MetallicRoughnessTexture *buildTextureRef }
}

type buildDocument struct {
	Asset       struct{ Version string }
	Scene       int
	Scenes      []struct{ Nodes []int }
	Nodes       []buildNode
	Meshes      []buildMesh
	Buffers     []struct{ ByteLength int }
	BufferViews []buildBufferView
	Accessors   []buildAccessor
	Images      []struct {
		BufferView *int
		MimeType   string
	}
	Textures []struct {
		Source  *int
		Sampler *int
	}
	Materials []buildMaterial
	Samplers  []json.RawMessage
	bin       *io.SectionReader
	window    [64 << 10]byte
}

func validateBuildGLB(data []byte) ([3]float64, error) {
	return validateBuildGLBReader(bytes.NewReader(data), int64(len(data)))
}

// ReaderAt keeps the upload cursor available to the subsequent storage operation.
func validateBuildGLBFile(file multipart.File, size int64) ([3]float64, error) {
	return validateBuildGLBReader(file, size)
}

func validateBuildGLBReader(file io.ReaderAt, size int64) ([3]float64, error) {
	var empty [3]float64
	if size < 28 || size > maxBuildModelBytes {
		return empty, errBuildGLB
	}
	var header [20]byte
	u32 := binary.LittleEndian.Uint32
	if _, err := file.ReadAt(header[:], 0); err != nil || string(header[:4]) != "glTF" || u32(header[4:]) != 2 || int64(u32(header[8:])) != size || string(header[16:]) != "JSON" {
		return empty, errBuildGLB
	}
	n := int(u32(header[12:]))
	if n <= 0 || n%4 != 0 || int64(n) > size-28 {
		return empty, errBuildGLB
	}
	if n > maxBuildJSONBytes {
		return empty, buildLimitError("场景描述字节数", int64(n), maxBuildJSONBytes)
	}
	raw := make([]byte, n)
	if _, err := file.ReadAt(raw, 20); err != nil {
		return empty, errBuildGLB
	}
	binHeader := int64(20 + n)
	binLength := size - binHeader - 8
	var chunk [8]byte
	if _, err := file.ReadAt(chunk[:], binHeader); err != nil || string(chunk[4:]) != "BIN\x00" || int64(u32(chunk[:])) != binLength || binLength%4 != 0 {
		return empty, errBuildGLB
	}
	// Unreferenced data need not be scanned, but the declared last byte must exist.
	if _, err := file.ReadAt(chunk[:1], size-1); err != nil {
		return empty, errBuildGLB
	}
	// Inspect all keys, including undeclared extensions inside nested objects.
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := checkBuildJSON(dec, 0, ""); err != nil {
		return empty, err
	}
	var doc buildDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return empty, errBuildGLB
	}
	if doc.Asset.Version != "2.0" || len(doc.Buffers) != 1 {
		return empty, errBuildGLB
	}
	n = doc.Buffers[0].ByteLength
	if n < 1 || int64(n) > binLength || binLength-int64(n) > 3 {
		return empty, errBuildGLB
	}
	doc.bin = io.NewSectionReader(file, binHeader+8, int64(n))
	if err := doc.checkStorage(); err != nil {
		return empty, err
	}
	if err := doc.checkMeshes(); err != nil {
		return empty, err
	}
	return doc.sceneBounds()
}

var buildPropertyNames = func() map[string]string {
	names := make(map[string]string)
	for _, key := range strings.Fields(`asset version scene scenes nodes meshes buffers bufferViews accessors images textures materials samplers
        byteLength byteOffset byteStride buffer normalized bufferView componentType count type min max primitives attributes indices mode material
        mesh children matrix scale rotation translation mimeType source sampler normalTexture occlusionTexture emissiveTexture
        pbrMetallicRoughness baseColorTexture metallicRoughnessTexture index`) {
		names[strings.ToLower(key)] = key
	}
	return names
}()

func checkBuildJSON(dec *json.Decoder, depth int, field string) error {
	if depth > 128 {
		return buildLimitError("场景描述嵌套层数", int64(depth), 128)
	}
	t, err := dec.Token()
	if err != nil {
		return errBuildGLB
	}
	switch t {
	case json.Delim('{'):
		seen := map[string]bool{}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return errBuildGLB
			}
			key, ok := k.(string)
			if !ok {
				return errBuildGLB
			}
			// Go's field matching ignores case, while glTF property names are case-sensitive.
			lower := strings.ToLower(key)
			if expected := buildPropertyNames[lower]; (expected != "" && expected != key) || strings.IndexFunc(key, func(r rune) bool { return r > 127 }) >= 0 {
				return errBuildGLB
			}
			if seen[lower] {
				return errBuildGLB
			}
			seen[lower] = true
			switch lower {
			case "uri", "extensions", "extensionsused", "extensionsrequired", "sparse", "animations", "skins", "skin", "targets", "weights", "cameras", "camera", "__proto__", "constructor", "prototype":
				return errBuildStatic
			}
			if err := checkBuildJSON(dec, depth+1, key); err != nil {
				return err
			}
		}
		_, err = dec.Token()
	case json.Delim('['):
		count := 0
		for dec.More() {
			count++
			if err := checkBuildJSON(dec, depth+1, ""); err != nil {
				return err
			}
		}
		if depth == 1 {
			if limit, ok := buildCollectionLimits[field]; ok && count > limit.count {
				return buildLimitError(limit.metric, int64(count), int64(limit.count))
			}
		}
		if field == "primitives" && count > maxBuildDraws {
			return buildLimitError("网格绘制批次", int64(count), maxBuildDraws)
		}
		_, err = dec.Token()
	}
	if err != nil {
		return errBuildGLB
	}
	return nil
}

// GLTFLoader shares an InterleavedBuffer only for this exact combination.
type buildInterleaveKey struct{ view, componentType, strideIndex, count int }
type buildInterleaveLayout struct {
	span       buildAccessor
	floatWords uint64 // maximum stride is 252 bytes, or 63 float32 words
}

func (d *buildDocument) checkFloatWords(a buildAccessor, words uint64) error {
	var offsets []int
	for words != 0 {
		offsets = append(offsets, 4*bits.TrailingZeros64(words))
		words &= words - 1
	}
	return d.scanAccessor(a, func(_ int, element []byte) error {
		for _, offset := range offsets {
			v := buildFloat(element[offset:])
			if math.IsNaN(v) || math.Abs(v) > 1e7 {
				return errBuildGLB
			}
		}
		return nil
	})
}

func (d *buildDocument) checkStorage() error {
	var viewBytes int64
	binSize := int(d.bin.Size())
	for _, v := range d.BufferViews {
		if v.Buffer == nil || *v.Buffer != 0 || v.ByteLength <= 0 || v.ByteLength > binSize || v.ByteOffset < 0 || v.ByteOffset > binSize-v.ByteLength {
			return errBuildGLB
		}
		// GLTFLoader copies each bufferView separately, including overlapping views.
		viewBytes += int64(v.ByteLength)
		if viewBytes > maxBuildModelBytes {
			return buildLimitError("缓冲视图累计字节数", viewBytes, maxBuildModelBytes)
		}
		if v.ByteStride != 0 && (v.ByteStride < 4 || v.ByteStride > 252 || v.ByteStride%4 != 0) {
			return errBuildGLB
		}
	}
	var totalBytes int64
	layouts := make(map[buildInterleaveKey]*buildInterleaveLayout)
	for i := range d.Accessors {
		a := &d.Accessors[i]
		if a.BufferView == nil || !buildIndex(*a.BufferView, len(d.BufferViews)) || a.Count < 1 {
			return errBuildGLB
		}
		if a.Count > maxBuildModelBytes {
			return buildLimitError("访问器元素数量", int64(a.Count), maxBuildModelBytes)
		}
		v := d.BufferViews[*a.BufferView]
		component := map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}[a.ComponentType]
		components := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[a.Type]
		a.elementSize = component * components
		if component == 0 || components == 0 || a.ByteOffset < 0 || a.ByteOffset > v.ByteLength || a.ByteOffset%component != 0 || (v.ByteOffset+a.ByteOffset)%component != 0 {
			return errBuildGLB
		}
		a.stride = v.ByteStride
		if a.stride == 0 {
			a.stride = a.elementSize
		}
		if a.stride < a.elementSize || int64(a.ByteOffset)+int64(a.stride)*int64(a.Count-1)+int64(a.elementSize) > int64(v.ByteLength) {
			return errBuildGLB
		}
		a.start = v.ByteOffset + a.ByteOffset
		cost := int64(a.Count) * int64(a.stride)
		if a.stride != a.elementSize {
			// GLTFLoader creates its typed array from the enclosing stride boundary
			// and includes the final stride's padding.
			withinStride := a.ByteOffset % a.stride
			start := a.ByteOffset - withinStride
			if withinStride+a.elementSize > a.stride || int64(start)+int64(a.Count)*int64(a.stride) > int64(v.ByteLength) {
				return errBuildGLB
			}
			key := buildInterleaveKey{*a.BufferView, a.ComponentType, start / a.stride, a.Count}
			layout, shared := layouts[key]
			if !shared {
				span := *a
				span.start, span.elementSize = v.ByteOffset+start, a.stride
				layout = &buildInterleaveLayout{span: span}
				layouts[key] = layout
			} else {
				cost = 0
			}
			if a.ComponentType == 5126 {
				layout.floatWords |= ((uint64(1) << components) - 1) << (withinStride / 4)
			}
		}
		totalBytes += cost
		if totalBytes > maxBuildModelBytes {
			return buildLimitError("访问器累计字节数", totalBytes, maxBuildModelBytes)
		}
		if a.ComponentType == 5126 && a.stride == a.elementSize {
			if err := d.checkFloatWords(*a, (uint64(1)<<components)-1); err != nil {
				return err
			}
		}
		for _, bounds := range [][]float64{a.Min, a.Max} {
			if bounds != nil && len(bounds) != components {
				return errBuildGLB
			}
			for _, v := range bounds {
				if math.Abs(v) > 1e7 {
					return errBuildGLB
				}
			}
		}
	}
	for _, layout := range layouts {
		if layout.floatWords != 0 {
			if err := d.checkFloatWords(layout.span, layout.floatWords); err != nil {
				return err
			}
		}
	}
	pixels := make([]int, len(d.Images))
	totalPixels := 0
	var encodedBytes int64
	for i, img := range d.Images {
		if img.BufferView == nil || !buildIndex(*img.BufferView, len(d.BufferViews)) {
			return errBuildGLB
		}
		v := d.BufferViews[*img.BufferView]
		encodedBytes += int64(v.ByteLength)
		if encodedBytes > maxBuildModelBytes {
			return buildLimitError("嵌入图片累计字节数", encodedBytes, maxBuildModelBytes)
		}
		cfg, format, err := image.DecodeConfig(io.NewSectionReader(d.bin, int64(v.ByteOffset), int64(v.ByteLength)))
		if err != nil || img.MimeType != "image/"+format || (format != "png" && format != "jpeg") {
			return errBuildStatic
		}
		if cfg.Width > 8192 || cfg.Height > 8192 {
			return buildLimitError("图片最长边像素数", int64(max(cfg.Width, cfg.Height)), 8192)
		}
		pixels[i] = cfg.Width * cfg.Height
		totalPixels += pixels[i]
		if totalPixels > maxBuildTexturePixels {
			return buildLimitError("嵌入图片累计像素数", int64(totalPixels), maxBuildTexturePixels)
		}
	}
	totalPixels = 0
	for _, t := range d.Textures {
		if t.Source == nil || !buildIndex(*t.Source, len(pixels)) || (t.Sampler != nil && !buildIndex(*t.Sampler, len(d.Samplers))) {
			return errBuildGLB
		}
		totalPixels += pixels[*t.Source]
		if totalPixels > maxBuildTexturePixels {
			return buildLimitError("纹理累计像素数", int64(totalPixels), maxBuildTexturePixels)
		}
	}
	for _, m := range d.Materials {
		for _, texture := range []*buildTextureRef{m.NormalTexture, m.OcclusionTexture, m.EmissiveTexture, m.PBRMetallicRoughness.BaseColorTexture, m.PBRMetallicRoughness.MetallicRoughnessTexture} {
			if texture != nil && (texture.Index == nil || !buildIndex(*texture.Index, len(d.Textures))) {
				return errBuildGLB
			}
		}
	}
	return nil
}

func buildIndex(i, size int) bool { return i >= 0 && i < size }

// Validate sequential windows of complete elements. The final element may omit
// stride padding, and interleaved accessors may start in the middle of a stride.
func (d *buildDocument) scanAccessor(a buildAccessor, visit func(int, []byte) error) error {
	for first := 0; first < a.Count; {
		count := min(a.Count-first, len(d.window)/a.stride)
		length := (count-1)*a.stride + a.elementSize
		if _, err := d.bin.ReadAt(d.window[:length], int64(a.start)+int64(first)*int64(a.stride)); err != nil {
			return errBuildGLB
		}
		for i := 0; i < count; i++ {
			start := i * a.stride
			if err := visit(first+i, d.window[start:start+a.elementSize]); err != nil {
				return err
			}
		}
		first += count
	}
	return nil
}

func buildFloat(p []byte) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(p)))
}

func buildGLBIndex(p []byte) uint32 {
	switch len(p) {
	case 1:
		return uint32(p[0])
	case 2:
		return uint32(binary.LittleEndian.Uint16(p))
	default:
		return binary.LittleEndian.Uint32(p)
	}
}

func validBuildAttribute(name string, a buildAccessor) bool {
	floating := a.ComponentType == 5126 && !a.Normalized
	colorOrUV := floating || (a.Normalized && (a.ComponentType == 5121 || a.ComponentType == 5123))
	switch {
	case name == "POSITION" || name == "NORMAL":
		return floating && a.Type == "VEC3"
	case name == "TANGENT":
		return floating && a.Type == "VEC4"
	case strings.HasPrefix(name, "TEXCOORD_"):
		return colorOrUV && a.Type == "VEC2"
	case strings.HasPrefix(name, "COLOR_"):
		return colorOrUV && (a.Type == "VEC3" || a.Type == "VEC4")
	default:
		return strings.HasPrefix(name, "_")
	}
}

func (d *buildDocument) checkMeshes() error {
	type indexUsage struct {
		vertices []uint64
		largest  uint32
	}
	// An index accessor can be reused across primitives and alternate scenes.
	usage := make(map[int]indexUsage)
	var bitsetBytes int64
	for i := range d.Meshes {
		m := &d.Meshes[i]
		if len(m.Primitives) == 0 {
			return errBuildGLB
		}
		for j := range m.Primitives {
			p := &m.Primitives[j]
			pi, ok := p.Attributes["POSITION"]
			if !ok || !buildIndex(pi, len(d.Accessors)) || (p.Mode != nil && *p.Mode != 4) {
				return errBuildStatic
			}
			if p.Material != nil && !buildIndex(*p.Material, len(d.Materials)) {
				return errBuildGLB
			}
			pos := d.Accessors[pi]
			if pos.ComponentType != 5126 || pos.Type != "VEC3" || pos.Normalized {
				return errBuildGLB
			}
			if len(p.Attributes) > 32 {
				return buildLimitError("单个图元顶点属性数量", int64(len(p.Attributes)), 32)
			}
			for name, ai := range p.Attributes {
				if !buildIndex(ai, len(d.Accessors)) || d.Accessors[ai].Count != pos.Count || !validBuildAttribute(name, d.Accessors[ai]) {
					return errBuildGLB
				}
			}
			count := pos.Count
			if p.Indices != nil {
				if !buildIndex(*p.Indices, len(d.Accessors)) {
					return errBuildGLB
				}
				index := d.Accessors[*p.Indices]
				count = index.Count
				if index.Type != "SCALAR" || index.Normalized || (index.ComponentType != 5121 && index.ComponentType != 5123 && index.ComponentType != 5125) || index.stride != index.elementSize {
					return errBuildGLB
				}
			}
			if count < 3 || count%3 != 0 {
				return errBuildGLB
			}
			cost := buildGeometryCount{vertices: int64(pos.Count), triangles: int64(count / 3), draws: 1}
			m.cost.add(cost)
			m.positionBytes += int64(pos.stride) * int64(pos.Count)
			if err := m.cost.check("单个网格"); err != nil {
				return err
			}
			if p.Indices != nil {
				ai := *p.Indices
				used, ok := usage[ai]
				if !ok {
					index := d.Accessors[ai]
					capacity := int64(pos.Count)
					if index.elementSize < 4 {
						capacity = min(capacity, int64(1)<<(8*index.elementSize))
					}
					words := (capacity + 63) / 64
					bitsetBytes += 8 * words
					if bitsetBytes > 64<<20 {
						return buildLimitError("独立索引顶点标记字节数", bitsetBytes, 64<<20)
					}
					used.vertices = make([]uint64, words)
					err := d.scanAccessor(index, func(_ int, element []byte) error {
						i := buildGLBIndex(element)
						if i >= uint32(pos.Count) {
							return errBuildGLB
						}
						used.vertices[i/64] |= uint64(1) << (i % 64)
						used.largest = max(used.largest, i)
						return nil
					})
					if err != nil {
						return err
					}
					usage[ai] = used
				}
				if used.largest >= uint32(pos.Count) {
					return errBuildGLB
				}
				p.referenced = used.vertices
			}
		}
	}
	return nil
}

// glTF matrices are column-major, with local transforms applied before the parent.
type buildMatrix [16]float64

func buildIdentity() buildMatrix { return buildMatrix{0: 1, 5: 1, 10: 1, 15: 1} }
func (parent buildMatrix) compose(local buildMatrix) (out buildMatrix) {
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			for k := 0; k < 4; k++ {
				out[4*col+row] += parent[4*k+row] * local[4*col+k]
			}
		}
	}
	return
}

func (n buildNode) transform() (buildMatrix, error) {
	m := buildIdentity()
	if n.Matrix != nil {
		if len(n.Matrix) != 16 || n.Scale != nil || n.Rotation != nil || n.Translation != nil {
			return m, errBuildGLB
		}
		copy(m[:], n.Matrix)
		if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
			return m, errBuildGLB
		}
		return m, nil
	}
	if n.Rotation != nil {
		if len(n.Rotation) != 4 {
			return m, errBuildGLB
		}
		x, y, z, w := n.Rotation[0], n.Rotation[1], n.Rotation[2], n.Rotation[3]
		if math.Abs(x*x+y*y+z*z+w*w-1) > 0.002 {
			return m, errBuildGLB
		}
		m = buildMatrix{1 - 2*(y*y+z*z), 2 * (x*y + z*w), 2 * (x*z - y*w), 0, 2 * (x*y - z*w), 1 - 2*(x*x+z*z), 2 * (y*z + x*w), 0, 2 * (x*z + y*w), 2 * (y*z - x*w), 1 - 2*(x*x+y*y), 0, 0, 0, 0, 1}
	}
	if n.Scale != nil {
		if len(n.Scale) != 3 {
			return m, errBuildGLB
		}
		for col, s := range n.Scale {
			for row := 0; row < 3; row++ {
				m[4*col+row] *= s
			}
		}
	}
	if n.Translation != nil {
		if len(n.Translation) != 3 {
			return m, errBuildGLB
		}
		copy(m[12:15], n.Translation)
	}
	return m, nil
}

type buildBounds struct{ min, max [3]float64 }

func emptyBuildBounds() buildBounds {
	inf := math.Inf(1)
	return buildBounds{min: [3]float64{inf, inf, inf}, max: [3]float64{-inf, -inf, -inf}}
}

// Translation can be applied to the extrema after the scan. Instances with
// the same mesh, rotation and scale therefore share a single bounds pass.
func (d *buildDocument) meshBounds(mesh *buildMesh, linear buildMatrix) (buildBounds, error) {
	bounds := emptyBuildBounds()
	for _, p := range mesh.Primitives {
		pos := d.Accessors[p.Attributes["POSITION"]]
		err := d.scanAccessor(pos, func(j int, element []byte) error {
			if p.referenced != nil && (j/64 >= len(p.referenced) || p.referenced[j/64]&(uint64(1)<<(j%64)) == 0) {
				return nil
			}
			x, y, z := buildFloat(element), buildFloat(element[4:]), buildFloat(element[8:])
			for axis := 0; axis < 3; axis++ {
				v := linear[axis]*x + linear[4+axis]*y + linear[8+axis]*z
				bounds.min[axis] = min(bounds.min[axis], v)
				bounds.max[axis] = max(bounds.max[axis], v)
			}
			return nil
		})
		if err != nil {
			return bounds, err
		}
	}
	return bounds, nil
}

func (d *buildDocument) sceneBounds() ([3]float64, error) {
	var dims [3]float64
	if !buildIndex(d.Scene, len(d.Scenes)) {
		return dims, errBuildGLB
	}
	world := make([]buildMatrix, len(d.Nodes))
	parented := make([]bool, len(d.Nodes))
	for i, n := range d.Nodes {
		m, err := n.transform()
		if err != nil {
			return dims, err
		}
		world[i] = m
		if n.Mesh != nil && !buildIndex(*n.Mesh, len(d.Meshes)) {
			return dims, errBuildGLB
		}
		for _, child := range n.Children {
			if !buildIndex(child, len(d.Nodes)) || parented[child] {
				return dims, errBuildGLB
			}
			parented[child] = true
		}
	}
	// A cycle in an unreferenced node is still an invalid glTF hierarchy.
	roots := make([]int, 0, len(d.Nodes))
	for i, hasParent := range parented {
		if !hasParent {
			roots = append(roots, i)
		}
	}
	for i := 0; i < len(roots); i++ {
		roots = append(roots, d.Nodes[roots[i]].Children...)
	}
	if len(roots) != len(d.Nodes) {
		return dims, errBuildGLB
	}
	// The loader selects one scene at a time. Compute subtree totals once,
	// then charge the roots of each scene to its own rendering budget.
	subtrees := make([]buildGeometryCount, len(d.Nodes))
	for j := len(roots) - 1; j >= 0; j-- {
		i := roots[j]
		n := d.Nodes[i]
		if n.Mesh != nil {
			subtrees[i] = d.Meshes[*n.Mesh].cost
		}
		for _, child := range n.Children {
			subtrees[i].add(subtrees[child])
		}
	}
	visible, active := make([]bool, len(d.Nodes)), make([]bool, len(d.Nodes))
	for s, scene := range d.Scenes {
		seen := make(map[int]bool)
		var cost buildGeometryCount
		for _, root := range scene.Nodes {
			if !buildIndex(root, len(d.Nodes)) || parented[root] || seen[root] {
				return dims, errBuildGLB
			}
			seen[root], visible[root] = true, true
			if s == d.Scene {
				active[root] = true
			}
			cost.add(subtrees[root])
		}
		if err := cost.check(fmt.Sprintf("第 %d 个场景", s+1)); err != nil {
			return dims, err
		}
	}
	depth := make([]int, len(d.Nodes))
	type placement struct {
		mesh   int
		linear buildMatrix
	}
	cache := make(map[placement]buildBounds)
	var scanned int64
	bounds := emptyBuildBounds()
	for _, i := range roots {
		if !visible[i] {
			continue
		}
		if depth[i] > 512 {
			return dims, buildLimitError("节点层级深度", int64(depth[i]), 512)
		}
		matrix := world[i]
		for _, v := range matrix {
			if math.IsNaN(v) || math.Abs(v) > 1e7 {
				return dims, errBuildGLB
			}
		}
		n := d.Nodes[i]
		for _, child := range n.Children {
			world[child] = matrix.compose(world[child])
			active[child], visible[child], depth[child] = active[i], true, depth[i]+1
		}
		if n.Mesh == nil {
			continue
		}
		linear := matrix
		linear[12], linear[13], linear[14] = 0, 0, 0
		key := placement{*n.Mesh, linear}
		extent, ok := cache[key]
		if !ok {
			mesh := &d.Meshes[*n.Mesh]
			scanned += mesh.positionBytes
			if scanned > 2*maxBuildModelBytes {
				return dims, buildLimitError("独立网格变换累计校验字节数", scanned, 2*maxBuildModelBytes)
			}
			var err error
			extent, err = d.meshBounds(mesh, linear)
			if err != nil {
				return dims, err
			}
			cache[key] = extent
		}
		for axis := 0; axis < 3; axis++ {
			lo, hi := extent.min[axis]+matrix[12+axis], extent.max[axis]+matrix[12+axis]
			if lo < -1e7 || hi > 1e7 {
				return dims, errBuildGLB
			}
			if active[i] {
				bounds.min[axis] = min(bounds.min[axis], lo)
				bounds.max[axis] = max(bounds.max[axis], hi)
			}
		}
	}
	if math.IsInf(bounds.min[0], 1) {
		return dims, errBuildGLB
	}
	for axis := range dims {
		dims[axis] = bounds.max[axis] - bounds.min[axis]
	}
	if max(dims[0], dims[1], dims[2]) <= 0 {
		return dims, errBuildGLB
	}
	return dims, nil
}
