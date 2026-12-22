// corners.wgsl for gpudraw rounded top corners of a transparent window

struct MatrixUniform {
	mvp: mat4x4<f32>,
	uvp: mat4x4<f32>, // last column = width, corner radius
};

@group(0) @binding(0)
var<uniform> matrix: MatrixUniform;

struct VertexInput {
	@location(0) position: vec2<f32>,
}

struct VertexOutput {
	@builtin(position) clip_position: vec4<f32>,
}

@vertex
fn vs_main(
	model: VertexInput,
) -> VertexOutput {
	var out: VertexOutput;
	let p3 = vec3<f32>(model.position, 1.0);
	let mv3 = mat3x3<f32>(matrix.mvp[0].xyz, matrix.mvp[1].xyz, matrix.mvp[2].xyz);
	out.clip_position = vec4<f32>(mv3 * p3, 1.0);
	return out;
}

// Fragment

// The result is multiplied with the color of the destination, and replaces
// its alpha: it is the coverage of the pixel by the window. The colors are
// linear, and the coverage applies to the sRGB values of them, as used by
// the compositor, so it is linear as well for the colors.
@fragment
fn fs_main(in: VertexOutput) -> @location(0) vec4<f32> {
	let width = matrix.uvp[3].x;
	let radius = matrix.uvp[3].y;
	let pos = in.clip_position.xy;
	if (radius <= 0.0 || pos.y >= radius) {
		return vec4<f32>(1.0);
	}
	let center = vec2<f32>(clamp(pos.x, radius, max(width - radius, radius)), radius);
	let cover = clamp(radius - distance(pos, center) + 0.5, 0.0, 1.0);
	return vec4<f32>(vec3<f32>(pow(cover, 2.2)), cover);
}

