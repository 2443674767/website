import * as THREE from 'three'

import shaderFragment from '../../shaders/projectBoard/fragment.glsl'
import shaderVertex from '../../shaders/projectBoard/vertex.glsl'

export default function(profile = false)
{
    const uniforms = {
        uTexture: { value: null },
        uTextureAlpha: { value: null },
        uColor: { value: null }
    }

    if(profile) uniforms.uReflection = { value: -1 }

    const material = new THREE.ShaderMaterial({
        wireframe: false,
        transparent: false,
        uniforms,
        defines: profile ? { PROFILE_BOARD: 1 } : {},
        vertexShader: shaderVertex,
        fragmentShader: shaderFragment
    })

    return material
}
