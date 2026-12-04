package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strings"
)

var (
	errBuildGLB    = errors.New("GLB 场景或几何数据无效")
	errBuildStatic = errors.New("请使用无扩展的静态三角网格，并将资源嵌入 GLB")
	errBuildBudget = errors.New("模型过于复杂，请减少顶点、三角面、节点或纹理")
)

const (
	maxBuildVertices     = 100000
	maxBuildTriangles    = 60000
	maxBuildDecodedBytes = 16 << 20
)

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
	Meshes      []struct{ Primitives []buildPrimitive }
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
	bin       []byte
}

func validateBuildGLB(data []byte) ([3]float64, error) {
	var empty [3]float64
	u32 := binary.LittleEndian.Uint32
	if len(data) < 28 || len(data) > maxBuildModelBytes || string(data[:4]) != "glTF" || u32(data[4:]) != 2 || int(u32(data[8:])) != len(data) || string(data[16:20]) != "JSON" {
		return empty, errBuildGLB
	}
	n := int(u32(data[12:]))
	if n <= 0 || n > 768<<10 || n%4 != 0 || n > len(data)-28 {
		return empty, errBuildGLB
	}
	binHeader := 20 + n
	bin := data[binHeader+8:]
	if string(data[binHeader+4:binHeader+8]) != "BIN\x00" || int(u32(data[binHeader:])) != len(bin) || len(bin)%4 != 0 {
		return empty, errBuildGLB
	}
	raw := data[20:binHeader]
	// Inspect all keys, including undeclared extensions inside nested objects.
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := checkBuildJSON(dec, 0); err != nil {
		return empty, err
	}
	doc := buildDocument{bin: bin}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return empty, errBuildGLB
	}
	if doc.Asset.Version != "2.0" || len(doc.Buffers) != 1 {
		return empty, errBuildGLB
	}
	n = doc.Buffers[0].ByteLength
	if n < 1 || n > len(bin) || len(bin)-n > 3 {
		return empty, errBuildGLB
	}
	doc.bin = bin[:n]
	if len(doc.Nodes) > 256 || len(doc.Meshes) > 128 || len(doc.Accessors) > 1024 || len(doc.BufferViews) > 1024 || len(doc.Materials) > 64 || len(doc.Scenes) > 16 || len(doc.Images) > 16 || len(doc.Textures) > 32 {
		return empty, errBuildBudget
	}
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

func checkBuildJSON(dec *json.Decoder, depth int) error {
	if depth > 48 {
		return errBuildBudget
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
			if err := checkBuildJSON(dec, depth+1); err != nil {
				return err
			}
		}
		_, err = dec.Token()
	case json.Delim('['):
		for dec.More() {
			if err := checkBuildJSON(dec, depth+1); err != nil {
				return err
			}
		}
		_, err = dec.Token()
	}
	if err != nil {
		return errBuildGLB
	}
	return nil
}

func (d *buildDocument) checkStorage() error {
	var viewBytes int
	for _, v := range d.BufferViews {
		if v.Buffer == nil || *v.Buffer != 0 || v.ByteLength <= 0 || v.ByteLength > len(d.bin) || v.ByteOffset < 0 || v.ByteOffset > len(d.bin)-v.ByteLength {
			return errBuildGLB
		}
		// GLTFLoader copies each bufferView separately, including overlapping views.
		viewBytes += v.ByteLength
		if viewBytes > maxBuildDecodedBytes {
			return errBuildBudget
		}
		if v.ByteStride != 0 && (v.ByteStride < 4 || v.ByteStride > 252 || v.ByteStride%4 != 0) {
			return errBuildGLB
		}
	}
	var totalBytes int
	for i := range d.Accessors {
		a := &d.Accessors[i]
		if a.BufferView == nil || !buildIndex(*a.BufferView, len(d.BufferViews)) || a.Count < 1 || a.Count > maxBuildTriangles*3 {
			return errBuildGLB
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
		if a.stride < a.elementSize || a.ByteOffset+a.stride*(a.Count-1)+a.elementSize > v.ByteLength {
			return errBuildGLB
		}
		if a.stride != a.elementSize {
			// GLTFLoader creates its typed array from the enclosing stride boundary
			// and includes the final stride's padding.
			withinStride := a.ByteOffset % a.stride
			start := a.ByteOffset - withinStride
			if withinStride+a.elementSize > a.stride || start+a.Count*a.stride > v.ByteLength {
				return errBuildGLB
			}
		}
		a.start = v.ByteOffset + a.ByteOffset
		totalBytes += a.Count * a.stride
		if totalBytes > maxBuildDecodedBytes {
			return errBuildBudget
		}
		if a.ComponentType == 5126 {
			for j := 0; j < a.Count; j++ {
				for k := 0; k < components; k++ {
					v := d.floatAt(*a, j, k)
					if math.IsNaN(v) || math.Abs(v) > 1e7 {
						return errBuildGLB
					}
				}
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
	pixels := make([]int, len(d.Images))
	totalPixels := 0
	for i, img := range d.Images {
		if img.BufferView == nil || !buildIndex(*img.BufferView, len(d.BufferViews)) {
			return errBuildGLB
		}
		v := d.BufferViews[*img.BufferView]
		cfg, format, err := image.DecodeConfig(bytes.NewReader(d.bin[v.ByteOffset : v.ByteOffset+v.ByteLength]))
		if err != nil || img.MimeType != "image/"+format || (format != "png" && format != "jpeg") {
			return errBuildStatic
		}
		if cfg.Width > 4096 || cfg.Height > 4096 {
			return errBuildBudget
		}
		pixels[i] = cfg.Width * cfg.Height
		totalPixels += pixels[i]
		if totalPixels > 16<<20 {
			return errBuildBudget
		}
	}
	totalPixels = 0
	for _, t := range d.Textures {
		if t.Source == nil || !buildIndex(*t.Source, len(pixels)) || (t.Sampler != nil && !buildIndex(*t.Sampler, len(d.Samplers))) {
			return errBuildGLB
		}
		totalPixels += pixels[*t.Source]
		if totalPixels > 16<<20 {
			return errBuildBudget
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
func (d *buildDocument) floatAt(a buildAccessor, i, k int) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(d.bin[a.start+a.stride*i+k*4:])))
}

func (d *buildDocument) indexAt(a buildAccessor, i int) uint32 {
	p := d.bin[a.start+a.stride*i:]
	switch a.ComponentType {
	case 5121:
		return uint32(p[0])
	case 5123:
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
	vertices, triangles, primitives := 0, 0, 0
	for _, m := range d.Meshes {
		if len(m.Primitives) == 0 {
			return errBuildGLB
		}
		for _, p := range m.Primitives {
			pi, ok := p.Attributes["POSITION"]
			if !ok || !buildIndex(pi, len(d.Accessors)) || (p.Mode != nil && *p.Mode != 4) {
				return errBuildStatic
			}
			if p.Material != nil && !buildIndex(*p.Material, len(d.Materials)) {
				return errBuildGLB
			}
			pos := d.Accessors[pi]
			if pos.ComponentType != 5126 || pos.Type != "VEC3" || pos.Normalized || len(p.Attributes) > 12 {
				return errBuildGLB
			}
			for name, ai := range p.Attributes {
				if !buildIndex(ai, len(d.Accessors)) || d.Accessors[ai].Count != pos.Count || !validBuildAttribute(name, d.Accessors[ai]) {
					return errBuildGLB
				}
			}
			vertices += pos.Count
			primitives++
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
			triangles += count / 3
			if count < 3 || count%3 != 0 {
				return errBuildGLB
			}
			if primitives > 256 || vertices > maxBuildVertices || triangles > maxBuildTriangles {
				return errBuildBudget
			}
			if p.Indices != nil {
				index := d.Accessors[*p.Indices]
				for i := 0; i < count; i++ {
					if d.indexAt(index, i) >= uint32(pos.Count) {
						return errBuildGLB
					}
				}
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

func (d *buildDocument) sceneBounds() ([3]float64, error) {
	var dims [3]float64
	if !buildIndex(d.Scene, len(d.Scenes)) {
		return dims, errBuildGLB
	}
	local := make([]buildMatrix, len(d.Nodes))
	parented := make([]bool, len(d.Nodes))
	for i, n := range d.Nodes {
		m, err := n.transform()
		if err != nil {
			return dims, err
		}
		local[i] = m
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
	// Validate all scene roots and count every instance loaded by the GLB loader.
	vertices, triangles, draws := 0, 0, 0
	for s, scene := range d.Scenes {
		seen := make([]bool, len(d.Nodes))
		minimum := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		maximum := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		var visit func(int, buildMatrix, int) error
		visit = func(i int, parent buildMatrix, depth int) error {
			if seen[i] || depth > 64 {
				return errBuildGLB
			}
			seen[i] = true
			n := d.Nodes[i]
			world := parent.compose(local[i])
			for _, v := range world {
				if math.IsNaN(v) || math.Abs(v) > 1e7 {
					return errBuildGLB
				}
			}
			if n.Mesh != nil {
				for _, p := range d.Meshes[*n.Mesh].Primitives {
					pos := d.Accessors[p.Attributes["POSITION"]]
					count := pos.Count
					if p.Indices != nil {
						count = d.Accessors[*p.Indices].Count
					}
					vertices += pos.Count
					triangles += count / 3
					draws++
					if vertices > maxBuildVertices || triangles > maxBuildTriangles || draws > 256 {
						return errBuildBudget
					}
					for j := 0; j < count; j++ {
						idx := j
						if p.Indices != nil {
							idx = int(d.indexAt(d.Accessors[*p.Indices], j))
						}
						x, y, z := d.floatAt(pos, idx, 0), d.floatAt(pos, idx, 1), d.floatAt(pos, idx, 2)
						for axis := 0; axis < 3; axis++ {
							v := world[axis]*x + world[4+axis]*y + world[8+axis]*z + world[12+axis]
							if math.Abs(v) > 1e7 {
								return errBuildGLB
							}
							minimum[axis] = min(minimum[axis], v)
							maximum[axis] = max(maximum[axis], v)
						}
					}
				}
			}
			for _, child := range n.Children {
				if err := visit(child, world, depth+1); err != nil {
					return err
				}
			}
			return nil
		}
		for _, root := range scene.Nodes {
			if !buildIndex(root, len(d.Nodes)) || parented[root] {
				return dims, errBuildGLB
			}
			if err := visit(root, buildIdentity(), 0); err != nil {
				return dims, err
			}
		}
		if s == d.Scene {
			if math.IsInf(minimum[0], 1) {
				return dims, errBuildGLB
			}
			for axis := range dims {
				dims[axis] = maximum[axis] - minimum[axis]
			}
			if max(dims[0], dims[1], dims[2]) <= 0 {
				return dims, errBuildGLB
			}
		}
	}
	return dims, nil
}
