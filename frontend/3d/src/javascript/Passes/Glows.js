import shaderFragment from '../../shaders/glows/fragment.glsl'
import shaderVertex from '../../shaders/glows/vertex.glsl'

import { Color, Vector2 } from 'three'
import { ShaderPass } from 'three/addons/postprocessing/ShaderPass.js'

const shader = {
    uniforms:
    {
        tDiffuse: { type: 't', value: null },
        uPosition: { type: 'v2', value: null },
        uRadius: { type: 'f', value: null },
        uColor: { type: 'v3', value: null },
        uAlpha: { type: 'f', value: null }
    },
    vertexShader: shaderVertex,
    fragmentShader: shaderFragment
}

export function createGlowsPass() {
    const pass = new ShaderPass(shader)
    pass.color = '#e9f3ff'
    const uniforms = pass.material.uniforms
    uniforms.uPosition.value = new Vector2(0, 0.25)
    uniforms.uRadius.value = 0.7
    uniforms.uColor.value = new Color(pass.color)
    uniforms.uAlpha.value = 0.14
    return pass
}
