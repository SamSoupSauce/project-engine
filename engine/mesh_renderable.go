package engine

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"unsafe"

	"github.com/go-gl/gl/v3.3-core/gl"
)

var (
	// ErrMissingMeshComponent indicates a MeshRenderable owner lacks an attached MeshComponent.
	ErrMissingMeshComponent = errors.New("renderable: owner GameObject requires an attached MeshComponent")
	// ErrMeshNotLoaded indicates the attached MeshComponent has no loaded GLTFAsset.
	ErrMeshNotLoaded = errors.New("renderable: MeshComponent has no loaded GLTF/GLB asset")
)

const defaultAmbientLight float32 = 0.66

const meshVertShaderSrc = `#version 330 core
layout (location = 0) in vec3 aPos;
layout (location = 1) in vec3 aColor;
layout (location = 2) in vec3 aNormal;

uniform mat4 uMVP;
uniform mat4 uModel;
uniform float uOutlineExpand;

out vec3 vColor;
out vec3 vNormal;
out vec3 vWorldPos;

void main() {
    vec3 position = aPos;
    if (uOutlineExpand > 0.0001 && length(aNormal) > 0.0001) {
        position += normalize(aNormal) * uOutlineExpand;
    }
    vec4 world = uModel * vec4(position, 1.0);
    gl_Position = uMVP * vec4(position, 1.0);
    vColor = aColor;
    vNormal = mat3(uModel) * aNormal;
    vWorldPos = world.xyz;
}
`

const meshFragShaderSrc = `#version 330 core
in vec3 vColor;
in vec3 vNormal;
in vec3 vWorldPos;
out vec4 FragColor;

const int MAX_POINT_LIGHTS = 16;
const int MAX_SPOT_LIGHTS = 8;

uniform vec3 uCameraPos;
uniform vec3 uTint;
uniform float uAmbient;
uniform float uAlpha;
uniform float uTransmission;
uniform float uEmissive;
uniform vec3 uSunDir;
uniform vec3 uSunColor;
uniform float uSunIntensity;
uniform float uOutlineMode;
uniform vec3 uOutlineColor;
uniform float uOutlineAlpha;
uniform float uRoughness;
uniform float uSpecular;

uniform int uPointCount;
uniform vec3 uPointPos[MAX_POINT_LIGHTS];
uniform vec3 uPointColor[MAX_POINT_LIGHTS];
uniform float uPointIntensity[MAX_POINT_LIGHTS];
uniform float uPointRange[MAX_POINT_LIGHTS];

uniform int uSpotCount;
uniform vec3 uSpotPos[MAX_SPOT_LIGHTS];
uniform vec3 uSpotDir[MAX_SPOT_LIGHTS];
uniform vec3 uSpotColor[MAX_SPOT_LIGHTS];
uniform float uSpotIntensity[MAX_SPOT_LIGHTS];
uniform float uSpotRange[MAX_SPOT_LIGHTS];
uniform vec2 uSpotCone[MAX_SPOT_LIGHTS]; // x = cos(outer), y = cos(inner)

vec3 shade(vec3 N, vec3 V, vec3 L, vec3 lightColor, float intensity, float attenuation) {
    float diffuse = max(dot(N, L), 0.0);
    vec3 H = normalize(L + V);
    float shininess = mix(64.0, 8.0, clamp(uRoughness, 0.0, 1.0));
    float spec = pow(max(dot(N, H), 0.0), shininess) * uSpecular;
    return lightColor * intensity * attenuation * (diffuse + spec);
}

void main() {
    vec3 base = vColor * uTint;
    vec3 N = normalize(vNormal);
    if (length(vNormal) < 0.0001) {
        N = vec3(0.0, 1.0, 0.0);
    }
    // Lamp shades are rendered two-sided so the inner surface receiving the
    // bulb light remains visible through the translucent outer surface.
    if (!gl_FrontFacing) {
        N = -N;
    }
    if (uOutlineMode > 1.5) {
        FragColor = vec4(uOutlineColor, 1.0);
        return;
    }
    vec3 V = normalize(uCameraPos - vWorldPos);
    vec3 lit = base * max(uAmbient, 0.0);
    lit += base * max(uEmissive, 0.0);
    // Hover highlight: only the grazing silhouette gets the emissive tint, so
    // the interior of the looked-at part stays untouched. This reads as an
    // outline over the edges rather than a tint over the whole object.
    float rim = 1.0 - smoothstep(0.02, 0.35, abs(dot(N, V)));
    lit += uOutlineColor * (uOutlineMode * rim * 8.0);

    for (int i = 0; i < MAX_POINT_LIGHTS; i++) {
        if (i >= uPointCount) { break; }
        vec3 toLight = uPointPos[i] - vWorldPos;
        float d = length(toLight);
        if (d < 0.0001) { continue; }
        float dn = d / uPointRange[i];
        // Windowed quadratic attenuation with a soft range edge.
        float fade = 1.0 - smoothstep(0.80, 1.0, dn);
        float attenuation = fade / (1.0 + d * d);
        vec3 L = toLight / d;
        // Use the normal Blinn-Phong response for both solid and translucent
        // shades; the extra transmission lobe below adds the bulb hotspot.
        lit += base * shade(N, V, L, uPointColor[i], uPointIntensity[i], attenuation);

        // A bulb inside a translucent shade lights the shade's inner surface.
        // The view-aligned lobe is what makes the bulb read as a shaped glow
        // through the fabric instead of a flat translucent shell.
        vec3 interiorN = gl_FrontFacing ? -N : N;
        float inner = max(dot(interiorN, L), 0.0);
        float viewAlign = max(dot(L, -V), 0.0);
        float bulbGlow = pow(viewAlign, 12.0) * (0.35 + 0.65 * inner);
        // Distance falloff around the bulb gives the shade a visible shaped
        // gradient even when the shade's own normal is not facing the bulb.
        float nearGlow = exp(-d * d * 18.0);
        // Transmission should retain the bulb's warm light even through dark
        // metal shades; otherwise a black shade stays a black shell. Keep this
        // tint explicit so a cool bulb does not turn the fabric cyan.
        vec3 transmittedTint = mix(vec3(1.0, 0.92, 0.78), base, 0.25);
        vec3 transmittedColor = vec3(1.0, 0.78, 0.52);
        lit += transmittedTint * transmittedColor *
            (uPointIntensity[i] * attenuation * uTransmission *
             (0.05 * inner + 8.0 * bulbGlow + 0.35 * nearGlow));
    }

    // One scene-wide directional key light, if a DirectionalLight is registered.
    lit += base * uSunColor * (uSunIntensity * max(dot(N, -uSunDir), 0.0));

    for (int i = 0; i < MAX_SPOT_LIGHTS; i++) {
        if (i >= uSpotCount) { break; }
        vec3 toLight = uSpotPos[i] - vWorldPos;
        float d = length(toLight);
        if (d > uSpotRange[i] || d < 0.0001) { continue; }
        vec3 L = toLight / d;
        float cosAngle = dot(-L, normalize(uSpotDir[i]));
        float cone = smoothstep(uSpotCone[i].x, uSpotCone[i].y, cosAngle);
        if (cone <= 0.0) { continue; }
        float dn = d / uSpotRange[i];
        float nearSoften = 0.45 * (1.0 - clamp(dn, 0.0, 1.0));
        float attenuation = 1.0 / (1.0 + dn * dn + nearSoften);
        lit += base * shade(N, V, L, uSpotColor[i], uSpotIntensity[i] * cone, attenuation);
    }

    // Transmission lifts the shaded surface slightly so a thin shade glows
    // from the bulb even where the front face normal points away from it.
    lit += base * uTransmission * 0.05;
    FragColor = vec4(lit, clamp(uAlpha, 0.0, 1.0));
}
`

const meshOutlineVertShaderSrc = `#version 330 core
layout (location = 0) in vec3 aPos;
layout (location = 2) in vec3 aNormal;

uniform mat4 uMVP;
uniform float uOutlineExpand;

void main() {
    vec3 position = aPos;
    if (uOutlineExpand > 0.0001 && length(aNormal) > 0.0001) {
        position += normalize(aNormal) * uOutlineExpand;
    }
    gl_Position = uMVP * vec4(position, 1.0);
}
`

const meshOutlineFragShaderSrc = `#version 330 core
uniform vec4 uOutlineColor;
out vec4 FragColor;

void main() {
    FragColor = uOutlineColor;
}
`

// MeshGLAPI abstracts OpenGL 3.3 vertex buffer and shader calls so MeshRenderable can be unit tested headlessly.
type MeshGLAPI interface {
	CreateShaderProgram() (program uint32, mvpLoc int32, err error)
	DeleteProgram(program uint32)
	GenVertexArray() uint32
	DeleteVertexArray(vao uint32)
	BindVertexArray(vao uint32)
	GenBuffer() uint32
	DeleteBuffer(vbo uint32)
	BindBuffer(target, buffer uint32)
	BufferDataFloat32(target uint32, data []float32)
	SetupPosColorNormalAttributes()
	UseProgram(program uint32)
	UniformLocation(program uint32, name string) int32
	UniformMatrix4fv(location int32, count int32, transpose bool, value *float32)
	Uniform3fv(location int32, count int32, value *float32)
	Uniform2fv(location int32, count int32, value *float32)
	Uniform1fv(location int32, count int32, value *float32)
	Uniform1i(location int32, value int32)
	PolygonModeWireframe(wireframe bool)
	DrawArraysTriangles(first, count int32)
}

// RealMeshGLAPI executes MeshGLAPI calls against OpenGL 3.3 Core.
type RealMeshGLAPI struct{}

func (RealMeshGLAPI) CreateShaderProgram() (uint32, int32, error) {
	vs, err := compileGLShader(gl.VERTEX_SHADER, meshVertShaderSrc)
	if err != nil {
		return 0, -1, err
	}
	defer gl.DeleteShader(vs)

	fs, err := compileGLShader(gl.FRAGMENT_SHADER, meshFragShaderSrc)
	if err != nil {
		return 0, -1, err
	}
	defer gl.DeleteShader(fs)

	prog := gl.CreateProgram()
	gl.AttachShader(prog, vs)
	gl.AttachShader(prog, fs)
	gl.LinkProgram(prog)

	var ok int32
	gl.GetProgramiv(prog, gl.LINK_STATUS, &ok)
	if ok == gl.FALSE {
		var logLen int32
		gl.GetProgramiv(prog, gl.INFO_LOG_LENGTH, &logLen)
		msg := make([]byte, logLen+1)
		gl.GetProgramInfoLog(prog, logLen, nil, &msg[0])
		gl.DeleteProgram(prog)
		return 0, -1, fmt.Errorf("mesh shader link failed: %s", string(msg))
	}
	mvpLoc := gl.GetUniformLocation(prog, gl.Str("uMVP\x00"))
	return prog, mvpLoc, nil
}

func (RealMeshGLAPI) DeleteProgram(p uint32)   { gl.DeleteProgram(p) }
func (RealMeshGLAPI) BindVertexArray(v uint32) { gl.BindVertexArray(v) }
func (RealMeshGLAPI) GenVertexArray() uint32 {
	var vao uint32
	gl.GenVertexArrays(1, &vao)
	return vao
}
func (RealMeshGLAPI) DeleteVertexArray(vao uint32) { gl.DeleteVertexArrays(1, &vao) }
func (RealMeshGLAPI) GenBuffer() uint32 {
	var vbo uint32
	gl.GenBuffers(1, &vbo)
	return vbo
}
func (RealMeshGLAPI) DeleteBuffer(vbo uint32)       { gl.DeleteBuffers(1, &vbo) }
func (RealMeshGLAPI) BindBuffer(target, buf uint32) { gl.BindBuffer(target, buf) }
func (RealMeshGLAPI) BufferDataFloat32(target uint32, data []float32) {
	if len(data) == 0 {
		return
	}
	gl.BufferData(target, len(data)*4, unsafe.Pointer(&data[0]), gl.STATIC_DRAW)
}
func (RealMeshGLAPI) SetupPosColorNormalAttributes() {
	stride := int32(9 * 4)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointerWithOffset(0, 3, gl.FLOAT, false, stride, 0)
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointerWithOffset(1, 3, gl.FLOAT, false, stride, 3*4)
	gl.EnableVertexAttribArray(2)
	gl.VertexAttribPointerWithOffset(2, 3, gl.FLOAT, false, stride, 6*4)
}
func (RealMeshGLAPI) UseProgram(p uint32) { gl.UseProgram(p) }
func (RealMeshGLAPI) UniformLocation(program uint32, name string) int32 {
	return gl.GetUniformLocation(program, gl.Str(name+"\x00"))
}
func (RealMeshGLAPI) UniformMatrix4fv(loc, count int32, transpose bool, value *float32) {
	gl.UniformMatrix4fv(loc, count, transpose, value)
}
func (RealMeshGLAPI) Uniform3fv(loc, count int32, value *float32) {
	gl.Uniform3fv(loc, count, value)
}
func (RealMeshGLAPI) Uniform2fv(loc, count int32, value *float32) {
	gl.Uniform2fv(loc, count, value)
}
func (RealMeshGLAPI) Uniform1fv(loc, count int32, value *float32) {
	gl.Uniform1fv(loc, count, value)
}
func (RealMeshGLAPI) Uniform1i(loc, value int32) {
	gl.Uniform1i(loc, value)
}
func (RealMeshGLAPI) SetAlphaBlending(enabled bool) {
	if enabled {
		gl.Enable(gl.BLEND)
		gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
		return
	}
	gl.Disable(gl.BLEND)
}

func (RealMeshGLAPI) SetDepthWrite(enabled bool) {
	if enabled {
		gl.DepthMask(true)
		return
	}
	gl.DepthMask(false)
}

func (RealMeshGLAPI) SetTwoSided(enabled bool) {
	if enabled {
		gl.Disable(gl.CULL_FACE)
		return
	}
	gl.Enable(gl.CULL_FACE)
}

func (RealMeshGLAPI) SetDepthFunc(funcID uint32) {
	gl.DepthFunc(funcID)
}

func (RealMeshGLAPI) SetFrontFaceCulling(enabled bool) {
	gl.Enable(gl.CULL_FACE)
	if enabled {
		gl.CullFace(gl.FRONT)
		return
	}
	gl.CullFace(gl.BACK)
}

func (RealMeshGLAPI) CreateOutlineShaderProgram() (uint32, int32, int32, int32, error) {
	vs, err := compileGLShader(gl.VERTEX_SHADER, meshOutlineVertShaderSrc)
	if err != nil {
		return 0, -1, -1, -1, err
	}
	defer gl.DeleteShader(vs)
	fs, err := compileGLShader(gl.FRAGMENT_SHADER, meshOutlineFragShaderSrc)
	if err != nil {
		return 0, -1, -1, -1, err
	}
	defer gl.DeleteShader(fs)
	prog := gl.CreateProgram()
	gl.AttachShader(prog, vs)
	gl.AttachShader(prog, fs)
	gl.LinkProgram(prog)
	var ok int32
	gl.GetProgramiv(prog, gl.LINK_STATUS, &ok)
	if ok == gl.FALSE {
		var logLen int32
		gl.GetProgramiv(prog, gl.INFO_LOG_LENGTH, &logLen)
		msg := make([]byte, logLen+1)
		gl.GetProgramInfoLog(prog, logLen, nil, &msg[0])
		gl.DeleteProgram(prog)
		return 0, -1, -1, -1, fmt.Errorf("outline shader link failed: %s", string(msg))
	}
	mvpLoc := gl.GetUniformLocation(prog, gl.Str("uMVP\x00"))
	expandLoc := gl.GetUniformLocation(prog, gl.Str("uOutlineExpand\x00"))
	colorLoc := gl.GetUniformLocation(prog, gl.Str("uOutlineColor\x00"))
	return prog, mvpLoc, expandLoc, colorLoc, nil
}

// SetLineWidth fattens wireframe outlines (clamped by the driver).
func (RealMeshGLAPI) SetLineWidth(width float32) {
	gl.LineWidth(width)
}

func (RealMeshGLAPI) Uniform1f(location int32, value float32) {
	gl.Uniform1f(location, value)
}

func (RealMeshGLAPI) Uniform4f(location int32, v0, v1, v2, v3 float32) {
	gl.Uniform4f(location, v0, v1, v2, v3)
}

func (RealMeshGLAPI) PolygonModeWireframe(wireframe bool) {
	if wireframe {
		gl.PolygonMode(gl.FRONT_AND_BACK, gl.LINE)
	} else {
		gl.PolygonMode(gl.FRONT_AND_BACK, gl.FILL)
	}
}
func (RealMeshGLAPI) DrawArraysTriangles(first, count int32) {
	gl.DrawArrays(gl.TRIANGLES, first, count)
}

// MeshRenderable is the concrete Renderable component for GameObjects with a MeshComponent
// and a TransformComponent. It uploads loaded .gltf/.glb geometry to OpenGL buffers and draws
// the entity using the TransformComponent's world-space transform.
type MeshRenderable struct {
	Owner         *GameObject
	Visible       bool
	Wireframe     bool
	Outlined      bool
	OutlineColor  Color
	OutlineWidth  float32
	Alpha         float32
	Transmission  float32
	DoubleSided   bool
	Emissive      float32
	GL            MeshGLAPI
	ConstraintErr error

	uploadedAsset *GLTFAsset
	program       uint32
	mvpLoc        int32
	vao           uint32
	vbo           uint32
	vertexCount   int32

	outlineProgram   uint32
	outlineMvpLoc    int32
	outlineExpandLoc int32
	outlineColorLoc  int32
}

// NewMeshRenderable creates a visible MeshRenderable using RealMeshGLAPI by default.
func NewMeshRenderable() *MeshRenderable {
	return &MeshRenderable{
		Visible:      true,
		OutlineColor: Color{R: 255, G: 199, B: 51, A: 255},
		OutlineWidth: DefaultOutlineGain,
		Alpha:        1,
		GL:           RealMeshGLAPI{},
	}
}

// Init implements Component and checks TransformComponent + MeshComponent constraints.
func (m *MeshRenderable) Init(owner *GameObject) {
	m.Owner = owner
	m.ConstraintErr = m.ValidateConstraint()
}

// Update implements Component.
func (m *MeshRenderable) Update(_ float32) {}

// SetOutlined toggles the glowing hover outline for this mesh.
func (m *MeshRenderable) SetOutlined(enabled bool) {
	if m == nil {
		return
	}
	m.Outlined = enabled
}

// IsOutlined reports whether this mesh currently has a hover outline.
func (m *MeshRenderable) IsOutlined() bool {
	return m != nil && m.Outlined
}

// SetOutlineColor sets the hover outline tint; a zero alpha keeps the default.
func (m *MeshRenderable) SetOutlineColor(c Color) {
	if m == nil || c.A == 0 {
		return
	}
	m.OutlineColor = c
}

// Destroy releases OpenGL shader/buffer objects cleanly.
func (m *MeshRenderable) Destroy() {
	m.DisposeGL()
	m.Owner = nil
}

// DisposeGL frees GPU VAO/VBO/shader resources allocated for this MeshRenderable.
func (m *MeshRenderable) DisposeGL() {
	if m == nil || m.GL == nil {
		return
	}
	if m.vbo != 0 {
		m.GL.DeleteBuffer(m.vbo)
		m.vbo = 0
	}
	if m.vao != 0 {
		m.GL.DeleteVertexArray(m.vao)
		m.vao = 0
	}
	if m.program != 0 {
		m.GL.DeleteProgram(m.program)
		m.program = 0
	}
	if m.outlineProgram != 0 {
		m.GL.DeleteProgram(m.outlineProgram)
		m.outlineProgram = 0
	}
	m.uploadedAsset = nil
	m.vertexCount = 0
}

// ValidateConstraint verifies that Owner has both TransformComponent and a loaded MeshComponent.
func (m *MeshRenderable) ValidateConstraint() error {
	if m == nil || m.Owner == nil {
		return ErrMissingTransformComponent
	}
	if m.Owner.GetTransformComponent() == nil {
		return ErrMissingTransformComponent
	}
	mc := m.Owner.GetMeshComponent()
	if mc == nil {
		return ErrMissingMeshComponent
	}
	if mc.Asset == nil {
		return ErrMeshNotLoaded
	}
	return nil
}

// Draw issues a lit draw with no dynamic lights (ambient only). Kept for
// callers/tests that only need the geometry pass.
func (m *MeshRenderable) Draw(viewProj [16]float32) error {
	return m.DrawWithLights(viewProj, nil, Vector3{}, [3]float32{1, 1, 1}, 0.5, 0.5)
}

// outlineStateGLAPI is implemented by the real GL backend to bracket a glowing
// outline shell draw. Test/mock backends can omit it and still exercise the
// normal forward path.
type outlineStateGLAPI interface {
	SetAlphaBlending(enabled bool)
	SetDepthWrite(enabled bool)
	SetTwoSided(enabled bool)
	SetDepthFunc(funcID uint32)
	SetFrontFaceCulling(enabled bool)
	CreateOutlineShaderProgram() (program uint32, mvpLoc, expandLoc, colorLoc int32, err error)
	Uniform1f(location int32, value float32)
	Uniform4f(location int32, v0, v1, v2, v3 float32)
}

// OutlineGlowLayers is the number of expanded silhouette shells used to create
// the soft hover glow around an interactable mesh.
const OutlineGlowLayers = 3

// transparentStateGLAPI is implemented by the real GL backend to bracket a
// translucent draw. Test/mock backends can omit it and still exercise the
// uniform/draw contract.
type transparentStateGLAPI interface {
	SetAlphaBlending(enabled bool)
	SetDepthWrite(enabled bool)
	SetTwoSided(enabled bool)
}

// DrawWithLights validates constraints, uploads geometry, binds material/light
// uniforms, and issues the OpenGL draw.
func (m *MeshRenderable) DrawWithLights(viewProj [16]float32, lights []LightData, cameraPos Vector3, tint [3]float32, roughness, specular float32) error {
	if m == nil || !m.Visible {
		return nil
	}
	if err := m.ValidateConstraint(); err != nil {
		m.ConstraintErr = err
		return err
	}
	m.ConstraintErr = nil

	if m.GL == nil {
		m.GL = RealMeshGLAPI{}
	}

	mc := m.Owner.GetMeshComponent()
	if m.uploadedAsset != mc.Asset || m.vao == 0 || m.program == 0 {
		if err := m.uploadFromAsset(mc.Asset); err != nil {
			return err
		}
	}
	if m.vertexCount == 0 {
		return nil
	}

	wt := m.Owner.GetTransformComponent().WorldTransform()
	model := transformToMat4(wt)
	mvp := mat4MulEngine(viewProj, model)

	m.GL.UseProgram(m.program)
	m.GL.UniformMatrix4fv(m.mvpLoc, 1, false, &mvp[0])
	m.GL.UniformMatrix4fv(m.GL.UniformLocation(m.program, "uModel"), 1, false, &model[0])
	m.uploadMaterialAndLights(lights, cameraPos, tint, roughness, specular)
	if m.Wireframe {
		m.GL.PolygonModeWireframe(true)
	}
	alpha := m.Alpha
	if alpha <= 0 {
		alpha = 1
	}
	transparent := alpha < 0.999
	var state transparentStateGLAPI
	if transparent {
		if api, ok := m.GL.(transparentStateGLAPI); ok {
			state = api
			state.SetAlphaBlending(true)
			state.SetDepthWrite(false)
			// A thin-walled shade has a visible outer surface and a visible
			// interior. Render both sides so the inner wall can catch the bulb's
			// glow instead of reading as a black hole through the translucent shell.
			state.SetTwoSided(m.DoubleSided)
		}
	}
	m.GL.BindVertexArray(m.vao)
	m.GL.DrawArraysTriangles(0, m.vertexCount)
	m.GL.BindVertexArray(0)
	if state != nil {
		state.SetDepthWrite(true)
		state.SetAlphaBlending(false)
		state.SetTwoSided(false)
	}
	if m.Wireframe {
		m.GL.PolygonModeWireframe(false)
	}
	m.GL.UseProgram(0)
	return nil
}

// DrawOutline renders a soft, multi-shell silhouette glow around this mesh.
// It uses the dedicated unlit outline program so the glow cannot inherit the
// surface shader's vertex/material colors, and draws after the forward pass.
func (m *MeshRenderable) DrawOutline(viewProj [16]float32, tint Color, width float32) error {
	if m == nil || !m.Visible || !m.Outlined {
		return nil
	}
	if err := m.ValidateConstraint(); err != nil {
		m.ConstraintErr = err
		return err
	}
	m.ConstraintErr = nil
	if m.GL == nil {
		m.GL = RealMeshGLAPI{}
	}
	state, ok := m.GL.(outlineStateGLAPI)
	if !ok {
		return nil
	}
	mc := m.Owner.GetMeshComponent()
	if m.uploadedAsset != mc.Asset || m.vao == 0 || m.program == 0 {
		if err := m.uploadFromAsset(mc.Asset); err != nil {
			return err
		}
	}
	if m.vertexCount == 0 {
		return nil
	}
	if m.program == 0 {
		return nil
	}

	if tint.A == 0 {
		tint = Color{R: 255, G: 199, B: 51, A: 255}
	}
	base := width
	if base >= 1.0 {
		base -= 1.0
	}
	if base <= 0 {
		base = 0.04
	}
	wt := m.Owner.GetTransformComponent().WorldTransform()
	model := transformToMat4(wt)
	mvp := mat4MulEngine(viewProj, model)

	// Use the normal mesh program with a solid-color fragment branch. The
	// outline is the same mesh, slightly expanded along its normals, drawn as
	// a fat wireframe after the lit object. This is deliberately not a
	// separate shader/program: the dedicated outline program has proven
	// unreliable on some drivers, while the main program is already warm.
	m.GL.UseProgram(m.program)
	m.GL.UniformMatrix4fv(m.GL.UniformLocation(m.program, "uMVP"), 1, false, &mvp[0])
	m.uploadMaterialAndLights(nil, Vector3{}, [3]float32{1, 1, 1}, 0.5, 0.5)
	locMode := m.GL.UniformLocation(m.program, "uOutlineMode")
	locColor := m.GL.UniformLocation(m.program, "uOutlineColor")
	locExpand := m.GL.UniformLocation(m.program, "uOutlineExpand")
	wireMode := float32(2)
	expand := base
	rgba := [3]float32{
		float32(tint.R) / 255.0,
		float32(tint.G) / 255.0,
		float32(tint.B) / 255.0,
	}
	m.GL.Uniform1fv(locMode, 1, &wireMode)
	m.GL.Uniform1fv(locExpand, 1, &expand)
	m.GL.Uniform3fv(locColor, 1, &rgba[0])

	state.SetAlphaBlending(true)
	state.SetDepthWrite(false)
	state.SetTwoSided(true)
	state.SetDepthFunc(gl.LEQUAL)
	if lw, ok := m.GL.(interface{ SetLineWidth(float32) }); ok {
		lw.SetLineWidth(3.0)
	}
	m.GL.PolygonModeWireframe(true)
	m.GL.BindVertexArray(m.vao)
	m.GL.DrawArraysTriangles(0, m.vertexCount)
	m.GL.BindVertexArray(0)
	m.GL.PolygonModeWireframe(false)
	if lw, ok := m.GL.(interface{ SetLineWidth(float32) }); ok {
		lw.SetLineWidth(1)
	}
	state.SetDepthFunc(gl.LESS)
	state.SetDepthWrite(true)
	state.SetAlphaBlending(false)
	state.SetTwoSided(false)
	m.GL.UseProgram(0)
	return nil
}

func (m *MeshRenderable) uploadMaterialAndLights(lights []LightData, cameraPos Vector3, tint [3]float32, roughness, specular float32) {
	loc := func(name string) int32 { return m.GL.UniformLocation(m.program, name) }
	m.GL.Uniform3fv(loc("uCameraPos"), 1, &[]float32{cameraPos.X, cameraPos.Y, cameraPos.Z}[0])
	m.GL.Uniform3fv(loc("uTint"), 1, &[]float32{tint[0], tint[1], tint[2]}[0])
	alpha := m.Alpha
	if alpha <= 0 {
		alpha = 1
	}
	m.GL.Uniform1fv(loc("uAmbient"), 1, &[]float32{defaultAmbientLight}[0])
	m.GL.Uniform1fv(loc("uAlpha"), 1, &[]float32{alpha}[0])
	m.GL.Uniform1fv(loc("uTransmission"), 1, &[]float32{m.Transmission}[0])
	m.GL.Uniform1fv(loc("uEmissive"), 1, &[]float32{m.Emissive}[0])
	sunDir := [3]float32{0, -1, 0}
	sunColor := [3]float32{0, 0, 0}
	sunIntensity := float32(0)
	for _, l := range lights {
		if l.Enabled && l.Kind == LightKindDirectional && l.Intensity > 0 {
			sunDir = [3]float32{l.Direction.X, l.Direction.Y, l.Direction.Z}
			sunColor = [3]float32{l.Color.X, l.Color.Y, l.Color.Z}
			sunIntensity = l.Intensity
			break
		}
	}
	m.GL.Uniform3fv(loc("uSunDir"), 1, &sunDir[0])
	m.GL.Uniform3fv(loc("uSunColor"), 1, &sunColor[0])
	m.GL.Uniform1fv(loc("uSunIntensity"), 1, &[]float32{sunIntensity}[0])
	m.GL.Uniform1fv(loc("uRoughness"), 1, &[]float32{roughness}[0])
	m.GL.Uniform1fv(loc("uSpecular"), 1, &[]float32{specular}[0])
	outlineMode := float32(0)
	if m.Outlined {
		outlineMode = 1
	}
	outlineColor := [3]float32{
		float32(m.OutlineColor.R) / 255.0,
		float32(m.OutlineColor.G) / 255.0,
		float32(m.OutlineColor.B) / 255.0,
	}
	outlineExpand := float32(0)
	m.GL.Uniform1fv(loc("uOutlineMode"), 1, &outlineMode)
	m.GL.Uniform1fv(loc("uOutlineExpand"), 1, &outlineExpand)
	m.GL.Uniform3fv(loc("uOutlineColor"), 1, &outlineColor[0])
	m.GL.Uniform1fv(loc("uOutlineAlpha"), 1, &outlineMode)

	pointPos := make([]float32, 0, 16*3)
	pointColor := make([]float32, 0, 16*3)
	pointIntensity := make([]float32, 0, 16)
	pointRange := make([]float32, 0, 16)
	spotPos := make([]float32, 0, 8*3)
	spotDir := make([]float32, 0, 8*3)
	spotColor := make([]float32, 0, 8*3)
	spotIntensity := make([]float32, 0, 8)
	spotRange := make([]float32, 0, 8)
	spotCone := make([]float32, 0, 8*2)

	for _, l := range lights {
		if !l.Enabled || l.Intensity <= 0 || l.Range <= 0 {
			continue
		}
		switch l.Kind {
		case LightKindPoint:
			if len(pointIntensity) >= 16 {
				continue
			}
			pointPos = append(pointPos, l.Position.X, l.Position.Y, l.Position.Z)
			pointColor = append(pointColor, l.Color.X, l.Color.Y, l.Color.Z)
			pointIntensity = append(pointIntensity, l.Intensity)
			pointRange = append(pointRange, l.Range)
		case LightKindSpot:
			if len(spotIntensity) >= 8 {
				continue
			}
			spotPos = append(spotPos, l.Position.X, l.Position.Y, l.Position.Z)
			spotDir = append(spotDir, l.Direction.X, l.Direction.Y, l.Direction.Z)
			spotColor = append(spotColor, l.Color.X, l.Color.Y, l.Color.Z)
			spotIntensity = append(spotIntensity, l.Intensity)
			spotRange = append(spotRange, l.Range)
			spotCone = append(spotCone, float32(math.Cos(float64(l.OuterConeDeg)*math.Pi/180)), float32(math.Cos(float64(l.InnerConeDeg)*math.Pi/180)))
		}
	}

	m.GL.Uniform1i(loc("uPointCount"), int32(len(pointIntensity)))
	if len(pointIntensity) > 0 {
		m.GL.Uniform3fv(loc("uPointPos[0]"), int32(len(pointIntensity)), &pointPos[0])
		m.GL.Uniform3fv(loc("uPointColor[0]"), int32(len(pointIntensity)), &pointColor[0])
		m.GL.Uniform1fv(loc("uPointIntensity[0]"), int32(len(pointIntensity)), &pointIntensity[0])
		m.GL.Uniform1fv(loc("uPointRange[0]"), int32(len(pointIntensity)), &pointRange[0])
	}
	m.GL.Uniform1i(loc("uSpotCount"), int32(len(spotIntensity)))
	if len(spotIntensity) > 0 {
		m.GL.Uniform3fv(loc("uSpotPos[0]"), int32(len(spotIntensity)), &spotPos[0])
		m.GL.Uniform3fv(loc("uSpotDir[0]"), int32(len(spotIntensity)), &spotDir[0])
		m.GL.Uniform3fv(loc("uSpotColor[0]"), int32(len(spotIntensity)), &spotColor[0])
		m.GL.Uniform1fv(loc("uSpotIntensity[0]"), int32(len(spotIntensity)), &spotIntensity[0])
		m.GL.Uniform1fv(loc("uSpotRange[0]"), int32(len(spotIntensity)), &spotRange[0])
		m.GL.Uniform2fv(loc("uSpotCone[0]"), int32(len(spotIntensity)), &spotCone[0])
	}
}

func (m *MeshRenderable) uploadFromAsset(asset *GLTFAsset) error {
	m.DisposeGL()

	verts := BuildInterleavedPosColorNormalVertices(asset)
	if len(verts) == 0 {
		return fmt.Errorf("renderable: glTF asset has zero drawable vertices")
	}

	prog, mvpLoc, err := m.GL.CreateShaderProgram()
	if err != nil {
		return err
	}
	vao := m.GL.GenVertexArray()
	vbo := m.GL.GenBuffer()

	m.GL.BindVertexArray(vao)
	m.GL.BindBuffer(gl.ARRAY_BUFFER, vbo)
	m.GL.BufferDataFloat32(gl.ARRAY_BUFFER, verts)
	m.GL.SetupPosColorNormalAttributes()
	m.GL.BindVertexArray(0)

	m.program = prog
	m.mvpLoc = mvpLoc
	m.vao = vao
	m.vbo = vbo
	m.uploadedAsset = asset
	m.vertexCount = int32(len(verts) / 9)
	return nil
}

// BuildInterleavedPosColorVertices flattens glTF primitives into non-indexed [x, y, z, r, g, b] triangles.
func BuildInterleavedPosColorVertices(asset *GLTFAsset) []float32 {
	if asset == nil {
		return nil
	}
	var out []float32
	for _, mesh := range asset.Meshes {
		for _, p := range mesh.Primitives {
			baseCol := [3]float32{0.85, 0.85, 0.85}
			if p.MaterialIndex >= 0 && p.MaterialIndex < len(asset.Materials) {
				f := asset.Materials[p.MaterialIndex].BaseColorFactor
				baseCol = [3]float32{f[0], f[1], f[2]}
			}
			appendVert := func(idx int) {
				if idx < 0 || idx >= len(p.Positions) {
					return
				}
				pos := p.Positions[idx]
				col := baseCol
				if idx < len(p.Colors) {
					col = [3]float32{p.Colors[idx][0], p.Colors[idx][1], p.Colors[idx][2]}
				}
				out = append(out, pos.X, pos.Y, pos.Z, col[0], col[1], col[2])
			}
			if len(p.Indices) > 0 {
				for _, idx := range p.Indices {
					appendVert(int(idx))
				}
			} else {
				for idx := range p.Positions {
					appendVert(idx)
				}
			}
		}
	}
	return out
}

// BuildInterleavedPosColorNormalVertices flattens glTF primitives into
// non-indexed [x,y,z, r,g,b, nx,ny,nz] triangles for the lit forward shader.
func BuildInterleavedPosColorNormalVertices(asset *GLTFAsset) []float32 {
	if asset == nil {
		return nil
	}
	var out []float32
	for _, mesh := range asset.Meshes {
		for _, p := range mesh.Primitives {
			baseCol := [3]float32{0.85, 0.85, 0.85}
			if p.MaterialIndex >= 0 && p.MaterialIndex < len(asset.Materials) {
				f := asset.Materials[p.MaterialIndex].BaseColorFactor
				baseCol = [3]float32{f[0], f[1], f[2]}
			}
			appendVert := func(idx int) {
				if idx < 0 || idx >= len(p.Positions) {
					return
				}
				pos := p.Positions[idx]
				col := baseCol
				if idx < len(p.Colors) {
					col = [3]float32{p.Colors[idx][0], p.Colors[idx][1], p.Colors[idx][2]}
				}
				normal := [3]float32{0, 1, 0}
				if idx < len(p.Normals) {
					n := p.Normals[idx]
					normal = [3]float32{n.X, n.Y, n.Z}
				}
				out = append(out, pos.X, pos.Y, pos.Z, col[0], col[1], col[2], normal[0], normal[1], normal[2])
			}
			if len(p.Indices) > 0 {
				for _, idx := range p.Indices {
					appendVert(int(idx))
				}
			} else {
				for idx := range p.Positions {
					appendVert(idx)
				}
			}
		}
	}
	return out
}

func transformToMat4(t Transform) [16]float32 {
	sx, sy, sz := t.Scale.X, t.Scale.Y, t.Scale.Z
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	if sz == 0 {
		sz = 1
	}
	rx := float64(t.Rotation.X) * math.Pi / 180.0
	ry := float64(t.Rotation.Y) * math.Pi / 180.0
	rz := float64(t.Rotation.Z) * math.Pi / 180.0

	cx, sxx := float32(math.Cos(rx)), float32(math.Sin(rx))
	cy, syy := float32(math.Cos(ry)), float32(math.Sin(ry))
	cz, szz := float32(math.Cos(rz)), float32(math.Sin(rz))

	// Rotation order Y * X * Z
	m00 := cy*cz + syy*sxx*szz
	m01 := cz*syy*sxx - cy*szz
	m02 := syy * cx
	m10 := cx * szz
	m11 := cx * cz
	m12 := -sxx
	m20 := cy*sxx*szz - syy*cz
	m21 := syy*szz + cy*cz*sxx
	m22 := cy * cx

	return [16]float32{
		m00 * sx, m10 * sx, m20 * sx, 0,
		m01 * sy, m11 * sy, m21 * sy, 0,
		m02 * sz, m12 * sz, m22 * sz, 0,
		t.Position.X, t.Position.Y, t.Position.Z, 1,
	}
}

func mat4MulEngine(a, b [16]float32) [16]float32 {
	var out [16]float32
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			var sum float32
			for k := 0; k < 4; k++ {
				sum += a[k*4+row] * b[col*4+k]
			}
			out[col*4+row] = sum
		}
	}
	return out
}

var meshRenderableType = reflect.TypeOf((*MeshRenderable)(nil))

// GetMeshRenderable returns the attached MeshRenderable on this GameObject, or nil.
func (go_ *GameObject) GetMeshRenderable() *MeshRenderable {
	if go_ == nil {
		return nil
	}
	if comp := go_.GetComponent(meshRenderableType); comp != nil {
		if mr, ok := comp.(*MeshRenderable); ok {
			return mr
		}
	}
	return nil
}

// DrawMeshRenderables renders all active GameObjects possessing a valid MeshRenderable + TransformComponent + MeshComponent.
type meshDrawEntry struct {
	obj    *GameObject
	mr     *MeshRenderable
	tint   [3]float32
	rough  float32
	spec   float32
	alpha  float32
	trans  float32
	emiss  float32
	twoSid bool
	dist2  float32
}

type meshOutlineEntry struct {
	mr    *MeshRenderable
	tint  Color
	width float32
}

func (s *BaseScene) DrawMeshRenderables(viewProj [16]float32) int {
	if s == nil || s.Root == nil {
		return 0
	}
	lights := s.CollectLights()
	cameraPos := s.Camera.Position
	drawn := 0
	var transparent []meshDrawEntry
	// Emissive props (bulbs) are small, bright objects that live inside lamp
	// shades. Draw them after the translucent shade so the shade's alpha layer
	// cannot paint the bulb into a dark silhouette.
	var glowOverlay []meshDrawEntry
	for _, obj := range s.collectAllObjects(false) {
		if obj == nil || !obj.Active {
			continue
		}
		mr := obj.GetMeshRenderable()
		if mr == nil || !mr.Visible {
			continue
		}
		tint := [3]float32{1, 1, 1}
		roughness, specular := float32(0.5), float32(0.5)
		alpha, transmission, twoSided := float32(1), float32(0), false
		emissive := float32(0)
		for _, c := range obj.Components {
			if mp, ok := c.(MaterialProvider); ok {
				tint, roughness, specular = mp.RenderTint()
			}
			if tp, ok := c.(TransparencyProvider); ok {
				alpha, transmission, twoSided = tp.RenderAlpha()
			}
			if ep, ok := c.(EmissiveProvider); ok {
				emissive = ep.RenderEmissive()
			}
		}
		mr.Alpha = alpha
		mr.Transmission = transmission
		mr.DoubleSided = twoSided
		mr.Emissive = emissive
		if emissive > 0 && alpha >= 0.999 {
			pos := obj.GetWorldTransform().Position
			dx, dy, dz := pos.X-cameraPos.X, pos.Y-cameraPos.Y, pos.Z-cameraPos.Z
			glowOverlay = append(glowOverlay, meshDrawEntry{
				obj: obj, mr: mr, tint: tint, rough: roughness, spec: specular,
				alpha: alpha, trans: transmission, emiss: emissive, twoSid: twoSided,
				dist2: dx*dx + dy*dy + dz*dz,
			})
			continue
		}
		if alpha < 0.999 {
			pos := obj.GetWorldTransform().Position
			dx, dy, dz := pos.X-cameraPos.X, pos.Y-cameraPos.Y, pos.Z-cameraPos.Z
			transparent = append(transparent, meshDrawEntry{
				obj: obj, mr: mr, tint: tint, rough: roughness, spec: specular,
				alpha: alpha, trans: transmission, emiss: emissive, twoSid: twoSided,
				dist2: dx*dx + dy*dy + dz*dz,
			})
			continue
		}
		if err := mr.DrawWithLights(viewProj, lights, cameraPos, tint, roughness, specular); err == nil {
			drawn++
		}
	}
	sort.SliceStable(transparent, func(i, j int) bool {
		return transparent[i].dist2 > transparent[j].dist2 // far to near
	})
	for _, e := range transparent {
		e.mr.Alpha = e.alpha
		e.mr.Transmission = e.trans
		e.mr.Emissive = e.emiss
		e.mr.DoubleSided = e.twoSid
		if err := e.mr.DrawWithLights(viewProj, lights, cameraPos, e.tint, e.rough, e.spec); err == nil {
			drawn++
		}
	}
	sort.SliceStable(glowOverlay, func(i, j int) bool {
		return glowOverlay[i].dist2 > glowOverlay[j].dist2
	})
	for _, e := range glowOverlay {
		e.mr.Alpha = e.alpha
		e.mr.Transmission = e.trans
		e.mr.Emissive = e.emiss
		e.mr.DoubleSided = e.twoSid
		if err := e.mr.DrawWithLights(viewProj, lights, cameraPos, e.tint, e.rough, e.spec); err == nil {
			drawn++
		}
	}
	// Draw the outline last: the wireframe is slightly expanded and tests
	// against the object's depth, so only the edges remain visible.
	for _, obj := range s.collectAllObjects(false) {
		if obj == nil || !obj.Active {
			continue
		}
		mr := obj.GetMeshRenderable()
		if mr == nil || !mr.Visible || !mr.IsOutlined() {
			continue
		}
		_ = mr.DrawOutline(viewProj, mr.OutlineColor, mr.OutlineWidth)
	}
	return drawn
}

type meshOutlineSceneEntry struct {
	obj    *GameObject
	mr     *MeshRenderable
	tint   [3]float32
	rough  float32
	spec   float32
	alpha  float32
	trans  float32
	emiss  float32
	twoSid bool
}

// DrawMeshRenderableOutlines draws hover glows through the stencil outline pass.
// It is separate from DrawMeshRenderables so headless tests can exercise mesh
// drawing without needing an OpenGL stencil context.
func (s *BaseScene) DrawMeshRenderableOutlines(viewProj [16]float32, pass *OutlinePass) int {
	if s == nil || s.Root == nil || pass == nil || pass.Program == 0 {
		return 0
	}
	lights := s.CollectLights()
	cameraPos := s.Camera.Position
	entries := make([]meshOutlineSceneEntry, 0, 8)
	commands := make([]DrawCommand, 0, 8)
	byID := make(map[string]int, 8)
	for _, obj := range s.collectAllObjects(false) {
		if obj == nil || !obj.Active {
			continue
		}
		mr := obj.GetMeshRenderable()
		if mr == nil || !mr.Visible || !mr.IsOutlined() {
			continue
		}
		tint := [3]float32{1, 1, 1}
		roughness, specular := float32(0.5), float32(0.5)
		alpha, transmission, twoSided := float32(1), float32(0), false
		emissive := float32(0)
		for _, c := range obj.Components {
			if mp, ok := c.(MaterialProvider); ok {
				tint, roughness, specular = mp.RenderTint()
			}
			if tp, ok := c.(TransparencyProvider); ok {
				alpha, transmission, twoSided = tp.RenderAlpha()
			}
			if ep, ok := c.(EmissiveProvider); ok {
				emissive = ep.RenderEmissive()
			}
		}
		id := fmt.Sprintf("outline_%d", len(entries))
		entries = append(entries, meshOutlineSceneEntry{
			obj: obj, mr: mr, tint: tint, rough: roughness, spec: specular,
			alpha: alpha, trans: transmission, emiss: emissive, twoSid: twoSided,
		})
		byID[id] = len(entries) - 1
		commands = append(commands, DrawCommand{
			WorldTransform: obj.GetWorldTransform(),
			MeshID:         id,
			Flags:          FlagVisible | FlagOutline,
			OutlineColor:   mr.OutlineColor,
			OutlineWidth:   mr.OutlineWidth,
		})
	}
	if len(entries) == 0 {
		return 0
	}
	drawn := 0
	pass.Execute(commands, func(cmd DrawCommand, isOutlinePass bool) {
		idx, ok := byID[cmd.MeshID]
		if !ok {
			return
		}
		e := entries[idx]
		if isOutlinePass {
			if err := e.mr.DrawOutline(viewProj, cmd.OutlineColor, cmd.OutlineWidth); err == nil {
				drawn++
			}
			return
		}
		e.mr.Alpha = e.alpha
		e.mr.Transmission = e.trans
		e.mr.Emissive = e.emiss
		e.mr.DoubleSided = e.twoSid
		if err := e.mr.DrawWithLights(viewProj, lights, cameraPos, e.tint, e.rough, e.spec); err == nil {
			drawn++
		}
	})
	return drawn
}
