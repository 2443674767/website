import * as T from 'three'

export function createSky(scene) {
    const backdrop = new T.Mesh(new T.SphereGeometry(420, 40, 20), new T.ShaderMaterial({
        side: T.BackSide, depthWrite: false,
        uniforms: Object.fromEntries(Object.entries({
            zenith: 0x78bfdc, horizon: 0xffebd0, nadir: 0x9ac6c8, sunlight: 0xffedbd
        }).map(([name, hex]) => [name, {value: new T.Color(hex)}])),
        vertexShader: `
            varying vec3 skyDirection;
            void main() {
                skyDirection = position;
                gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.);
            }`,
        fragmentShader: `
            varying vec3 skyDirection;
            uniform vec3 zenith, horizon, nadir, sunlight;
            void main() {
                vec3 d = normalize(skyDirection);
                vec3 sky = mix(horizon, zenith, smoothstep(-.07, .37, d.y));
                sky = mix(sky, nadir, smoothstep(.02, .51, -d.y));
                float lightAngle = dot(d, normalize(vec3(-.54,.28,-.83)));
                sky = mix(sky, sunlight, pow(max(lightAngle, 0.), 16.) * .33);
                sky = mix(sky, sunlight, smoothstep(.99920,.99932,lightAngle));
                gl_FragColor = vec4(sky, 1.);
                #include <colorspace_fragment>
            }`
    }))
    backdrop.renderOrder = -10
    backdrop.frustumCulled = false
    scene.add(backdrop)

    // One instanced mesh draws the cloud archipelago beneath and beyond the islands.
    const clouds = new T.InstancedMesh(new T.IcosahedronGeometry(1, 1),
        new T.MeshLambertMaterial({color: 0xfff8ea, emissive: 0x91b5bd, emissiveIntensity: .48, flatShading: true}), 220)
    let seed = 12941
    const random = () => (seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0) / 4294967296
    const puff = new T.Object3D()
    for(let bank = 0; bank < 44; bank++) {
        const angle = random() * Math.PI * 2, radius = 50 + random() * 195
        const x = Math.cos(angle) * radius, z = Math.sin(angle) * radius - 32
        const y = radius > 115 ? -17 + random() * 34 : -42 - random() * 12
        for(let i = 0; i < 5; i++) {
            const size = 5 + random() * 6
            puff.position.set(x + (i - 2) * 5.2, y + random() * 2, z + random() * 6)
            puff.scale.set(size * 1.6, size * (.32 + random() * .22), size)
            puff.rotation.y = random() * 4
            puff.updateMatrix()
            clouds.setMatrixAt(bank * 5 + i, puff.matrix)
        }
    }
    scene.add(clouds)
    scene.fog = new T.FogExp2(0xe7daca, .0063)
    scene.add(new T.HemisphereLight(0xfffae9, 0xb1becd, 1.65))
    const sun = new T.DirectionalLight(0xffedc7, 2)
    sun.position.set(-48, 68, 24)
    scene.add(sun)
    return backdrop
}
