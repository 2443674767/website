import * as THREE from 'three'

const inspectionHeading = Math.PI / 2
const turnTime = 0.52
const stopTime = 1.15
const walkingSpeed = 3.15
const flexAxis = new THREE.Vector3(0, 1, 0)

function turn(from, to, progress)
{
    const difference = Math.atan2(Math.sin(to - from), Math.cos(to - from))
    return from + difference * THREE.MathUtils.smoothstep(progress, 0, 1)
}

export default class ExhibitPatrol
{
    constructor(model, x, y, matcap, running = true)
    {
        this.container = new THREE.Group()
        this.container.name = '2026-exhibit-patrol'
        this.model = model
        this.container.add(model)

        // The supplied A2 is Z-up, authored in millimeters, with its head along -X.
        model.scale.setScalar(0.00215)
        model.rotation.z = Math.PI
        model.updateMatrixWorld(true)
        const bounds = new THREE.Box3().setFromObject(model)
        this.modelGround = -bounds.min.z + 0.03
        model.position.z = this.modelGround

        const texture = matcap.clone()
        texture.colorSpace = THREE.SRGBColorSpace
        texture.needsUpdate = true
        const material = new THREE.MeshMatcapMaterial({ matcap: texture, color: 0xbecddd })
        this.joints = []
        model.traverse(node =>
        {
            if(node.isSkinnedMesh) node.material = material
            const joint = /^(HIP|KNEE)_(FL|FR|RL|RR)$/.exec(node.name)
            if(joint)
            {
                this.joints.push({
                    node,
                    rest: node.quaternion.clone(),
                    knee: joint[1] === 'KNEE',
                    phase: joint[2] === 'FL' || joint[2] === 'RR' ? 0 : Math.PI
                })
            }
        })

        const points = [
            [-5.5, 1.35, true],
            [0, 1.35, true],
            [5.5, 1.35, true],
            [6.7, -4.85, false],
            [-6.7, -4.85, false]
        ].map(([dx, dy, inspect]) => ({ position: new THREE.Vector3(x + dx, y + dy, 0), inspect }))
        const angles = points.map(({ position }, index) =>
        {
            const next = points[(index + 1) % points.length].position
            return Math.atan2(next.y - position.y, next.x - position.x)
        })
        this.segments = points.map((point, index) =>
        {
            const next = points[(index + 1) % points.length]
            const heading = angles[index]
            const fromHeading = point.inspect ? inspectionHeading : angles[(index + points.length - 1) % points.length]
            const toHeading = next.inspect ? inspectionHeading : heading
            return {
                from: point.position, to: next.position, fromHeading, heading, toHeading,
                travel: point.position.distanceTo(next.position) / walkingSpeed,
                inspect: next.inspect
            }
        })

        this.container.position.copy(points[0].position)
        this.container.rotation.z = inspectionHeading
        this.segmentIndex = 0
        this.elapsed = 0
        this.phase = 0
        this.stride = 0
        this.jointRotation = new THREE.Quaternion()
        this.running = running
    }

    update(delta)
    {
        const dt = Math.min(delta * 0.001, 0.06)
        let cadence = 0
        if(this.running)
        {
            const segment = this.segments[this.segmentIndex]
            const arrival = turnTime + segment.travel
            const settle = arrival + (segment.inspect ? turnTime : 0)
            this.elapsed += dt
            if(this.elapsed < turnTime)
            {
                this.container.rotation.z = turn(segment.fromHeading, segment.heading, this.elapsed / turnTime)
                cadence = 0.36
            }
            else if(this.elapsed < arrival)
            {
                const progress = (this.elapsed - turnTime) / segment.travel
                this.container.position.lerpVectors(segment.from, segment.to, progress)
                this.container.rotation.z = segment.heading
                cadence = 1
            }
            else
            {
                this.container.position.copy(segment.to)
                this.container.rotation.z = turn(segment.heading, segment.toHeading, (this.elapsed - arrival) / turnTime)
                if(this.elapsed < settle) cadence = 0.36
                if(this.elapsed >= settle + (segment.inspect ? stopTime : 0))
                {
                    this.segmentIndex = (this.segmentIndex + 1) % this.segments.length
                    this.elapsed = 0
                }
            }
        }

        this.stride = THREE.MathUtils.lerp(this.stride, cadence, 1 - Math.exp(-dt * 10))
        if(this.stride < 0.002) this.stride = 0
        this.phase = (this.phase + dt * 13 * this.stride) % (Math.PI * 2)
        this.model.position.z = this.modelGround + (1 - Math.cos(this.phase * 2)) * 0.025 * this.stride
        for(const { node, rest, knee, phase } of this.joints)
        {
            const step = this.phase + phase
            const angle = knee ? Math.max(0, Math.sin(step + 0.48)) * 0.42 : Math.cos(step) * 0.29
            node.quaternion.copy(rest).multiply(this.jointRotation.setFromAxisAngle(flexAxis, angle * this.stride))
        }
    }
}
