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
const jsonLength = original.readUInt32LE(12)
const source = JSON.parse(original.subarray(20, 20 + jsonLength))
const binary = original.subarray(28 + jsonLength)
const ext = 'EXT_meshopt_compression'
const catalogURL = new URL('model-files.json', front)
const libraryURL = new URL('../../deploy/model-library.json', front)
const catalog = JSON.parse(readFileSync(catalogURL)), library = JSON.parse(readFileSync(libraryURL))
delete catalog.skyIslands
delete catalog.skyFlightOverview
delete library['models/sky-islands/overview.glb']
for(const name of Object.keys(catalog)) if(name.startsWith('skyChunk')) delete catalog[name]
for(const path of Object.keys(library)) if(path.startsWith('models/sky-islands/chunks/')) delete library[path]

function pad4(buffer, value = 0) {
    return Buffer.concat([buffer, Buffer.alloc((4 - buffer.length % 4) % 4, value)])
}

class FlightGLB {
    json = {asset:source.asset, scene:0, scenes:[{nodes:[]}], nodes:[], meshes:[], materials:source.materials,
        extensionsRequired:[ext], extensionsUsed:[ext], accessors:[], bufferViews:[]}
    buffers = []
    written = 0
    decoded = 0

    addAccessor(array, definition, indices = false) {
        const stride = array.byteLength / definition.count
        const mode = indices ? 'INDICES' : 'ATTRIBUTES'
        const bytes = new Uint8Array(array.buffer, array.byteOffset, array.byteLength)
        const encoded = MeshoptEncoder.encodeGltfBuffer(bytes, definition.count, stride, mode)
        const view = {buffer:1, byteOffset:this.decoded, byteLength:bytes.length, target:indices ? 34963 : 34962,
            extensions:{[ext]:{buffer:0, byteOffset:this.written, byteLength:encoded.length,
                byteStride:stride, count:definition.count, mode}}}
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

function attribute(index) {
    const accessor = source.accessors[index]
    const view = source.bufferViews[accessor.bufferView]
    if(view.byteStride || accessor.byteOffset || accessor.sparse) throw Error('Expected tightly packed Blender accessor')
    const Type = {5123:Uint16Array,5125:Uint32Array,5126:Float32Array}[accessor.componentType]
    return new Type(binary.buffer, binary.byteOffset + (view.byteOffset || 0), view.byteLength / Type.BYTES_PER_ELEMENT)
}

const minPoint = () => [Infinity, Infinity, Infinity]
const maxPoint = () => [-Infinity, -Infinity, -Infinity]
const sectors = new Map()
const overview = new FlightGLB()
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
function simplify(primitive, offset, proxy) {
    const positions = attribute(primitive.attributes.POSITION)
    const colors = attribute(primitive.attributes.COLOR_0)
    const indices = attribute(primitive.indices)
    const cells = new Map(), remap = []
    for(let i = 0; i < positions.length; i += 3) {
        const position = Array.from(positions.subarray(i, i+3), (value, k) => value + offset[k])
        const key = position.map(v => Math.round(v / 1.65)).join(',')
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
        const attributes = {}
        for(const [key, index] of Object.entries(primitive.attributes)) {
            attributes[key] = file.addAccessor(attribute(index), source.accessors[index])
        }
        const indices = file.addAccessor(attribute(primitive.indices), source.accessors[primitive.indices], true)
        file.addMesh(node, {...primitive, attributes, indices})
        const pos = source.accessors[primitive.attributes.POSITION]
        for(let k = 0; k < 3; k++) {
            min[k] = Math.min(min[k], pos.min[k] + offset[k])
            max[k] = Math.max(max[k], pos.max[k] + offset[k])
        }
        simplify(primitive, offset, proxy)
    }
    file.save(name, 'chunks/' + name.slice(8) + '.glb')
    const count = proxy.positions.length / 3
    const positionMin = minPoint(), positionMax = maxPoint()
    proxy.positions.forEach((v,i) => {
        positionMin[i%3] = Math.min(positionMin[i%3], v)
        positionMax[i%3] = Math.max(positionMax[i%3], v)
    })
    const POSITION = overview.addAccessor(new Float32Array(proxy.positions),
        {componentType:5126, count, type:'VEC3', min:positionMin, max:positionMax})
    const COLOR_0 = overview.addAccessor(new Uint8Array(proxy.colors), {componentType:5121,count,type:'VEC4',normalized:true})
    const indices = overview.addAccessor(new Uint16Array(proxy.indices), {componentType:5123,count:proxy.indices.length,type:'SCALAR'}, true)
    overview.addMesh({name,extras:{min,max}}, {material:0,attributes:{POSITION,COLOR_0},indices})
}
overview.save('skyFlightOverview', 'overview.glb')
writeFileSync(catalogURL, JSON.stringify(catalog, null, 2) + '\n')
writeFileSync(libraryURL, JSON.stringify(library, null, 2) + '\n')
