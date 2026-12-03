uniform sampler2D uTexture;
uniform vec3 uColor;
uniform float uTextureAlpha;

#ifdef PROFILE_BOARD
uniform float uReflection;
#endif

varying vec2 vUv;

void main()
{
    vec4 textureColor = texture2D(uTexture, vUv);
    #ifdef PROFILE_BOARD
    // A soft reflection crosses the display; all four image edges remain stationary.
    float band = 1.0 - smoothstep(0.0, 0.16, abs(vUv.y + vUv.x * 0.10 - uReflection));
    textureColor.rgb = mix(textureColor.rgb, vec3(1.0, 0.97, 0.92), band * 0.045);
    #endif

    gl_FragColor = mix(vec4(uColor, 1.0), textureColor, uTextureAlpha);
	#include <colorspace_fragment>
}
