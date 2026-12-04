// Run with Node after exporting islands.glb from Blender. Detailed chunks retain the
// exact vertex, normal, colour and index arrays. Only the distant overview is simplified.
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { createHash } from 'node:crypto'
import meshoptimizer from 'meshoptimizer'

const {MeshoptEncoder} = meshoptimizer
await MeshoptEncoder.ready
const front = new URL('../../', import.meta.url)
const models = new URL('static/models/sky-islands/', front)
const chunks = new URL('chunks/', models)
mkdirSync(chunks, {recursive:true})
const original = readFileSync(new URL('islands.glb', models))
function unpack(bytes) {
    const length = bytes.readUInt32LE(12)
    return [JSON.parse(bytes.subarray(20, 20 + length)), bytes.subarray(28 + length)]
}
const [source, binary] = unpack(original)
const ext = 'EXT_meshopt_compression'
const catalogURL = new URL('model-files.json', front)
const libraryURL = new URL('../../deploy/model-library.json', front)
const catalog = JSON.parse(readFileSync(catalogURL)), library = JSON.parse(readFileSync(libraryURL))
const blend = 'Meridian_Archipelago.blend'
library['sky-islands/' + blend] = createHash('sha256').update(readFileSync(new URL(blend, import.meta.url))).digest('hex')
library['models/sky-islands/islands.glb'] = createHash('sha256').update(original).digest('hex')
delete catalog.skyIslands
delete catalog.skyFlightOverview
delete library['models/sky-islands/overview.glb']
for(const name of Object.keys(catalog)) if(name.startsWith('skyChunk')) delete catalog[name]
for(const path of Object.keys(library)) if(path.startsWith('models/sky-islands/chunks/')) delete library[path]

function pad4(buffer, value = 0) {
    return Buffer.concat([buffer, Buffer.alloc((4 - buffer.length % 4) % 4, value)])
}

class FlightGLB {
    constructor(document = source) {
        this.json = {asset:document.asset, scene:0, scenes:[{nodes:[]}], nodes:[], meshes:[], materials:document.materials,
            extensionsRequired:[ext], extensionsUsed:[ext], accessors:[], bufferViews:[]}
    }
    buffers = []
    written = 0
    decoded = 0

    addAccessor(array, definition, mode = 'ATTRIBUTES') {
        const stride = array.byteLength / definition.count
        const indices = mode !== 'ATTRIBUTES'
        const bytes = new Uint8Array(array.buffer, array.byteOffset, array.byteLength)
        const encoded = MeshoptEncoder.encodeGltfBuffer(bytes, definition.count, stride, mode)
        const view = {buffer:1, byteOffset:this.decoded, byteLength:bytes.length, target:indices ? 34963 : 34962,
            extensions:{[ext]:{buffer:0, byteOffset:this.written, byteLength:encoded.length,
                byteStride:stride, count:definition.count, mode}}}
        if(definition.type === 'VEC3' && definition.componentType === 5122) view.byteStride = stride
        const data = pad4(encoded)
        this.written += data.length
        this.decoded += Math.ceil(bytes.length / 4) * 4
        this.buffers.push(data)
        const bufferView = this.json.bufferViews.push(view) - 1
        return this.json.accessors.push({...definition, bufferView}) - 1
    }

    addMesh(node, primitive) {
        const mesh = this.json.meshes.push({name:node.name, primitives:[primitive]}) - 1
        this.addNode({...node, mesh})
    }

    addNode(node) {
        this.json.scenes[0].nodes.push(this.json.nodes.push(node) - 1)
    }

    save(id, filename) {
        this.json.buffers = [{byteLength:this.written}, {byteLength:this.decoded, extensions:{[ext]:{fallback:true}}}]
        const json = pad4(Buffer.from(JSON.stringify(this.json)), 32)
        const glb = [Buffer.alloc(20), json, Buffer.alloc(8), ...this.buffers]
        const header = glb[0]
        header.write('glTF'); header.writeUInt32LE(2, 4); header.writeUInt32LE(28 + json.length + this.written, 8)
        header.writeUInt32LE(json.length, 12); header.write('JSON', 16)
        glb[2].writeUInt32LE(this.written); glb[2].write('BIN\0', 4)
        const file = Buffer.concat(glb)
        writeFileSync(new URL(filename, models), file)
        const path = 'models/sky-islands/' + filename
        catalog[id] = path
        library[path] = createHash('sha256').update(file).digest('hex')
    }
}

function attribute(index, document = source, data = binary) {
    const accessor = document.accessors[index]
    const view = document.bufferViews[accessor.bufferView]
    if(view.byteStride || accessor.byteOffset || accessor.sparse) throw Error('Expected tightly packed Blender accessor')
    const Type = {5123:Uint16Array,5125:Uint32Array,5126:Float32Array}[accessor.componentType]
    return new Type(data.buffer, data.byteOffset + (view.byteOffset || 0), view.byteLength / Type.BYTES_PER_ELEMENT)
}

function copyMesh(file, node, primitive, document, data) {
    const attributes = {}
    for(const [key, index] of Object.entries(primitive.attributes)) {
        attributes[key] = file.addAccessor(attribute(index, document, data), document.accessors[index])
    }
    const index = primitive.indices
    const indices = file.addAccessor(attribute(index, document, data), document.accessors[index], 'INDICES')
    file.addMesh(node, {...primitive, attributes, indices})
}

// The aircraft is needed before flight. Apply the same lossless packing to its
// authored geometry, preserving each rotor node and transform for animation.
const dronePath = 'petrel.glb'
const droneBytes = readFileSync(new URL(dronePath, models))
const [drone, droneData] = unpack(droneBytes)
if(!drone.extensionsRequired?.includes(ext)) {
    const packed = new FlightGLB(drone)
    for(const node of drone.nodes) {
        copyMesh(packed, node, drone.meshes[node.mesh].primitives[0], drone, droneData)
    }
    packed.save('skyDrone', dronePath)
}

const minPoint = () => [Infinity, Infinity, Infinity]
const maxPoint = () => [-Infinity, -Infinity, -Infinity]
const sectors = new Map()
const overview = new FlightGLB()
overview.json.extensionsRequired.push('KHR_mesh_quantization')
overview.json.extensionsUsed.push('KHR_mesh_quantization')
for(const node of source.nodes) {
    if(node.children || node.scale || node.rotation || node.matrix) throw Error('Unexpected transform on ' + node.name)
    if(node.mesh === undefined) { overview.addNode(node); continue }
    const label = node.name.replace(/^Realm_|^Landmark_|_Landmarks$/g, '')
    const name = 'skyChunk' + label.split('_').map(word => word[0].toUpperCase() + word.slice(1)).join('')
    if(!sectors.has(name)) sectors.set(name, [])
    sectors.get(name).push(node)
}

// Weld vertices into metre-scale cells, averaging their positions and paint. Keep
// each original object's grid independent so separate landmark parts retain colour.
function simplify(primitive, offset, proxy, architecture) {
    const positions = attribute(primitive.attributes.POSITION)
    const colors = attribute(primitive.attributes.COLOR_0)
    const indices = attribute(primitive.indices)
    const cells = new Map(), remap = []
    for(let i = 0; i < positions.length; i += 3) {
        const position = Array.from(positions.subarray(i, i+3), (value, k) => value + offset[k])
        // Timber, plaster and tile must not blend when a distant roof corner
        // shares a cell with a column. Preserve these paint boundaries on halls.
        const size = architecture ? 0.95 : 1.65
        const cellKey = position.map(v => Math.round(v / size)).join(',')
        const paint = architecture ? Array.from(colors.subarray(i,i+3), v => Math.round(v*6)).join(',') : ''
        const key = cellKey + '/' + paint
        if(!cells.has(key)) cells.set(key, {id:cells.size, coords:[0,0,0], rgb:[0,0,0], count:0})
        const cell = cells.get(key)
        cell.count++
        for(let k = 0; k < 3; k++) {
            cell.coords[k] += position[k]
            cell.rgb[k] += colors[i+k]
        }
        remap.push(cell.id)
    }
    const start = proxy.positions.length / 3
    for(const cell of cells.values()) {
        proxy.positions.push(...cell.coords.map(v => Math.round(v / cell.count * 32) / 32))
        proxy.colors.push(...cell.rgb.map(v => Math.round(Math.min(1, v / cell.count) * 255)), 255)
    }
    const faces = new Set()
    for(let i = 0; i < indices.length; i += 3) {
        const tri = [remap[indices[i]], remap[indices[i+1]], remap[indices[i+2]]]
        if(new Set(tri).size < 3) continue
        const key = [...tri].sort((a,b) => a-b).join(',')
        if(faces.has(key)) continue
        faces.add(key)
        proxy.indices.push(...tri.map(x => x+start))
    }
}

for(const [name, nodes] of [...sectors].sort(([a],[b]) => a.localeCompare(b))) {
    const file = new FlightGLB()
    const min = minPoint(), max = maxPoint()
    const proxy = {positions:[],colors:[],indices:[]}
    for(const node of nodes) {
        const primitives = source.meshes[node.mesh].primitives
        if(primitives.length !== 1) throw Error('Expected one material on ' + node.name)
        const primitive = primitives[0], offset = node.translation || [0,0,0]
        copyMesh(file, node, primitive, source, binary)
        const pos = source.accessors[primitive.attributes.POSITION]
        for(let k = 0; k < 3; k++) {
            min[k] = Math.min(min[k], pos.min[k] + offset[k])
            max[k] = Math.max(max[k], pos.max[k] + offset[k])
        }
        const architecture = /^(Landmark_(intro|information|blog|requirements|chat)|(Beacon_Head|Mill_Hill|North_Pines|Atlas_Observatory)_Landmarks)$/.test(node.name)
        simplify(primitive, offset, proxy, architecture)
    }
    file.save(name, 'chunks/' + name.slice(8) + '.glb')
    const count = proxy.positions.length / 3
    const positionMin = minPoint(), positionMax = maxPoint()
    proxy.positions.forEach((v,i) => {
        positionMin[i%3] = Math.min(positionMin[i%3], v)
        positionMax[i%3] = Math.max(positionMax[i%3], v)
    })
    // Vertices are already snapped to 1/32 metre by the proxy builder. Use
    // signed shorts plus node scale to represent those exact world positions.
    // glTF requires each vertex attribute element to start on a 4-byte boundary.
    const packed = new Int16Array(count * 4)
    for(let i=0; i<count; i++) {
        for(let axis=0; axis<3; axis++) packed[i*4+axis] = proxy.positions[i*3+axis] * 32
    }
    const POSITION = overview.addAccessor(packed, {componentType:5122, count, type:'VEC3',
        min:positionMin.map(v => v * 32), max:positionMax.map(v => v * 32)})
    const COLOR_0 = overview.addAccessor(new Uint8Array(proxy.colors), {componentType:5121,count,type:'VEC4',normalized:true})
    const indices = overview.addAccessor(new Uint16Array(proxy.indices), {componentType:5123,count:proxy.indices.length,type:'SCALAR'}, 'TRIANGLES')
    overview.addMesh({name,scale:[1/32,1/32,1/32],extras:{min,max}}, {material:0,attributes:{POSITION,COLOR_0},indices})
}
overview.save('skyFlightOverview', 'overview.glb')
writeFileSync(catalogURL, JSON.stringify(catalog, null, 2) + '\n')
writeFileSync(libraryURL, JSON.stringify(library, null, 2) + '\n')
