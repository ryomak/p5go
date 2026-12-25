package p5go

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ShaderBuilder describes a shader in Go. See Canvas.BuildShader.
//
// The description is not run for every pixel. It runs once and records the
// calculation, which is then translated into GLSL. That means:
//
//   - Go loops, functions and slices can be used to put a calculation together.
//   - A Go if cannot depend on an Expr. Use Expr.If instead.
//
// Values that differ between the corners of a shape, such as Position, are
// blended smoothly between them when they are used for a color.
type ShaderBuilder struct {
	position *Expr // in clip space
	color    *Expr
	discards []*Expr
}

// Expr is a value inside of a shader: a number, a vector of 2 to 4 numbers, a
// condition or a matrix.
//
// Its methods return new values and never change the old one. Where a method
// takes an any, pass another *Expr or a Go number. A single number combined
// with a vector is applied to every part of the vector.
type Expr struct {
	kind exprKind
	op   exprOp
	text string // the GLSL code, with %s for each argument
	args []*Expr
	read func() any // for uniforms
}

// Texture is a picture inside of a shader.
type Texture struct{ sampler *Expr }

type exprKind int

// The kinds up to vec4 are also the number of components.
const (
	kindFloat exprKind = iota + 1
	kindVec2
	kindVec3
	kindVec4
	kindBool
	kindMat3
	kindMat4
	kindTexture
)

func (k exprKind) glsl() string {
	return [...]string{"", "float", "vec2", "vec3", "vec4", "bool", "mat3", "mat4", "sampler2D"}[k]
}

func (k exprKind) String() string {
	return [...]string{"nothing", "a number", "a vector of 2", "a vector of 3", "a vector of 4",
		"a condition", "a 3x3 matrix", "a 4x4 matrix", "a texture"}[k]
}

func (k exprKind) numeric() bool { return k >= kindFloat && k <= kindVec4 }

type exprOp int

const (
	opCompute   exprOp = iota // text with args
	opIf                      // args[0] decides between args[1] and args[2]
	opLiteral                 // text
	opBuiltin                 // text is a uniform that p5 sets, or a variable of GLSL
	opAttribute               // text is an attribute that p5 sets
	opUniform                 // read gives the value
	opPerVertex               // args[0], computed for every corner
	opPixel                   // text, only known for pixels
)

func shaderPanic(format string, args ...any) {
	panic("p5go: shader: " + fmt.Sprintf(format, args...))
}

func compute(kind exprKind, text string, args ...*Expr) *Expr {
	return &Expr{kind: kind, op: opCompute, text: text, args: args}
}

// toExpr turns a Go number into an Expr.
func toExpr(value any) *Expr {
	var number float64
	switch v := value.(type) {
	case *Expr:
		if v == nil {
			shaderPanic("got a nil *Expr")
		}
		return v
	case float64:
		number = v
	case float32:
		number = float64(v)
	case int:
		number = float64(v)
	default:
		shaderPanic("expected an *Expr or a number, got a %T", value)
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		shaderPanic("%v cannot be used in a shader", number)
	}
	text := strconv.FormatFloat(number, 'g', -1, 64)
	if !strings.ContainsAny(text, ".e") {
		text += ".0"
	}
	if number < 0 {
		text = "(" + text + ")"
	}
	return &Expr{kind: kindFloat, op: opLiteral, text: text}
}

func toNumeric(method string, value any) *Expr {
	e := toExpr(value)
	if !e.kind.numeric() {
		shaderPanic("%s does not work with %v", method, e.kind)
	}
	return e
}

func toKind(method string, kind exprKind, value any) *Expr {
	e := toExpr(value)
	if e.kind != kind {
		shaderPanic("%s needs %v, got %v", method, kind, e.kind)
	}
	return e
}

// widen makes all values as large as the largest one, by repeating single numbers.
func widen(method string, values ...any) (exprKind, []*Expr) {
	kind := kindFloat
	args := make([]*Expr, len(values))
	for i, v := range values {
		args[i] = toNumeric(method, v)
		kind = max(kind, args[i].kind)
	}
	for i, a := range args {
		if a.kind == kind {
			continue
		}
		if a.kind != kindFloat {
			shaderPanic("%s cannot combine %v and %v", method, a.kind, kind)
		}
		args[i] = compute(kind, kind.glsl()+"(%s)", a)
	}
	return kind, args
}

// ---- What goes into a shader ----

// UniformFloat is a number that comes from Go.
func (s *ShaderBuilder) UniformFloat(value func() float64) *Expr {
	return &Expr{kind: kindFloat, op: opUniform, read: func() any { return value() }}
}

// UniformBool is a condition that comes from Go.
func (s *ShaderBuilder) UniformBool(value func() bool) *Expr {
	return &Expr{kind: kindBool, op: opUniform, read: func() any { return value() }}
}

// UniformVec2 is a vector of 2 numbers that comes from Go.
func (s *ShaderBuilder) UniformVec2(value func() (x, y float64)) *Expr {
	return &Expr{kind: kindVec2, op: opUniform, read: func() any {
		x, y := value()
		return [2]float64{x, y}
	}}
}

// UniformVec3 is a vector of 3 numbers that comes from Go.
func (s *ShaderBuilder) UniformVec3(value func() (x, y, z float64)) *Expr {
	return &Expr{kind: kindVec3, op: opUniform, read: func() any {
		x, y, z := value()
		return [3]float64{x, y, z}
	}}
}

// UniformVec4 is a vector of 4 numbers that comes from Go.
func (s *ShaderBuilder) UniformVec4(value func() (x, y, z, w float64)) *Expr {
	return &Expr{kind: kindVec4, op: opUniform, read: func() any {
		x, y, z, w := value()
		return [4]float64{x, y, z, w}
	}}
}

// UniformMat3 is a 3x3 matrix that comes from Go, column by column.
func (s *ShaderBuilder) UniformMat3(value func() [9]float64) *Expr {
	return &Expr{kind: kindMat3, op: opUniform, read: func() any { return value() }}
}

// UniformMat4 is a 4x4 matrix that comes from Go, column by column.
func (s *ShaderBuilder) UniformMat4(value func() [16]float64) *Expr {
	return &Expr{kind: kindMat4, op: opUniform, read: func() any { return value() }}
}

// UniformTexture is a picture that comes from Go: a graphics buffer made with
// CreateGraphics, or a js.Value such as an image or a p5 framebuffer.
func (s *ShaderBuilder) UniformTexture(value func() any) Texture {
	return Texture{&Expr{kind: kindTexture, op: opUniform, read: value}}
}

// At returns the color of the picture at a place as a vector of 4: red, green,
// blue and alpha, from 0 to 1. The place goes from 0 to 1 in x and y, and
// (0, 0) is the top left corner of an image.
func (t Texture) At(place *Expr) *Expr {
	if t.sampler == nil {
		shaderPanic("the texture was not made with UniformTexture")
	}
	return compute(kindVec4, "texture2D(%s, %s)", t.sampler, toKind("At", kindVec2, place))
}

func attribute(kind exprKind, name string) *Expr {
	return &Expr{kind: kind, op: opAttribute, text: name}
}

func builtin(kind exprKind, name string) *Expr {
	return &Expr{kind: kind, op: opBuiltin, text: name}
}

// Position is the place on the shape as a vector of 3, before Translate,
// Rotate and Scale. p5 stores Box, Sphere, Cylinder and similar shapes with a
// size of about 1 and scales them, so for these it does not include the size.
func (s *ShaderBuilder) Position() *Expr { return attribute(kindVec3, "aPosition") }

// Normal is the direction in which the surface faces, as a vector of 3, before
// Rotate and Scale.
func (s *ShaderBuilder) Normal() *Expr { return attribute(kindVec3, "aNormal") }

// TexCoord is the place on the shape as a vector of 2 from 0 to 1.
func (s *ShaderBuilder) TexCoord() *Expr { return attribute(kindVec2, "aTexCoord") }

// FillColor is the color set with Fill, as a vector of 4 from 0 to 1. In a
// shape made with BeginShape, every vertex can have its own.
func (s *ShaderBuilder) FillColor() *Expr {
	return s.PerVertex(builtin(kindBool, "uUseVertexColor").If(
		attribute(kindVec4, "aVertexColor"), builtin(kindVec4, "uMaterialColor")))
}

// CameraPosition is the place as seen from the camera, as a vector of 3: x
// points right, y points down and z points toward the viewer.
func (s *ShaderBuilder) CameraPosition() *Expr {
	return s.PerVertex(s.ToCamera(s.Position()))
}

// ToCamera applies Translate, Rotate, Scale and the camera to a place, a vector
// of 3: from the space of Position to the one of CameraPosition.
func (s *ShaderBuilder) ToCamera(position *Expr) *Expr {
	return builtin(kindMat4, "uModelViewMatrix").Mul(s.Vec(toKind("ToCamera", kindVec3, position), 1)).XYZ()
}

// CameraNormal is the direction in which the surface faces as seen from the
// camera, as a vector of 3 with the length 1.
func (s *ShaderBuilder) CameraNormal() *Expr {
	return s.PerVertex(builtin(kindMat3, "uNormalMatrix").Mul(s.Normal())).Normalize()
}

// PixelPosition is the place on the canvas in real pixels, as a vector of 2.
// (0, 0) is the bottom left corner. It can only be used for the color.
func (s *ShaderBuilder) PixelPosition() *Expr {
	return &Expr{kind: kindVec2, op: opPixel, text: "gl_FragCoord.xy"}
}

// PerVertex computes a value only for the corners of a shape and blends it
// between them, instead of computing it for every pixel. This is faster.
func (s *ShaderBuilder) PerVertex(value *Expr) *Expr {
	return &Expr{kind: toNumeric("PerVertex", value).kind, op: opPerVertex, args: []*Expr{value}}
}

// Vec puts numbers and vectors together into one vector of 2 to 4 numbers.
func (s *ShaderBuilder) Vec(parts ...any) *Expr {
	size := 0
	args := make([]*Expr, len(parts))
	for i, p := range parts {
		args[i] = toNumeric("Vec", p)
		size += int(args[i].kind)
	}
	if size < 2 || size > 4 {
		shaderPanic("Vec needs 2 to 4 numbers, got %d", size)
	}
	return compute(exprKind(size), exprKind(size).glsl()+"(%s"+strings.Repeat(", %s", len(args)-1)+")", args...)
}

// Random returns a number from 0 to 1 that looks random but is always the same
// for the same place, a vector of 2 or 3.
func (s *ShaderBuilder) Random(place *Expr) *Expr { return s.noise("Random", "p5goRandom", place) }

// Noise returns a number from 0 to 1 that changes smoothly from place to place,
// a vector of 2 or 3. Add up several sizes of it to get clouds.
func (s *ShaderBuilder) Noise(place *Expr) *Expr { return s.noise("Noise", "p5goNoise", place) }

func (s *ShaderBuilder) noise(method, function string, place *Expr) *Expr {
	if k := toExpr(place).kind; k != kindVec2 && k != kindVec3 {
		shaderPanic("%s needs a vector of 2 or 3, got %v", method, k)
	}
	return compute(kindFloat, function+"(%s)", place)
}

// ---- What comes out of a shader ----

// SetColor sets the color of a pixel, from 0 to 1: a gray value, a vector of 3
// for red, green and blue, or a vector of 4 with alpha.
func (s *ShaderBuilder) SetColor(color any) {
	e := toNumeric("SetColor", color)
	switch e.kind {
	case kindFloat:
		s.color = compute(kindVec4, "vec4(vec3(%s), 1.0)", e)
	case kindVec3:
		s.color = compute(kindVec4, "vec4(%s, 1.0)", e)
	case kindVec4: // p5 expects colors that are already multiplied by alpha
		s.color = s.Vec(e.XYZ().Mul(e.W()), e.W())
	default:
		shaderPanic("SetColor needs a number or a vector of 3 or 4, got %v", e.kind)
	}
}

// Discard leaves a pixel out where the condition is true.
func (s *ShaderBuilder) Discard(condition *Expr) {
	s.discards = append(s.discards, toKind("Discard", kindBool, condition))
}

// SetPosition moves a corner of the shape to another place, a vector of 3. Like
// Position, the place is the one before Translate, Rotate and Scale.
func (s *ShaderBuilder) SetPosition(position *Expr) {
	s.SetCameraPosition(s.ToCamera(toKind("SetPosition", kindVec3, position)))
}

// SetCameraPosition moves a corner of the shape to a place as seen from the
// camera, a vector of 3. See CameraPosition.
func (s *ShaderBuilder) SetCameraPosition(position *Expr) {
	toKind("SetCameraPosition", kindVec3, position)
	s.SetClipPosition(builtin(kindMat4, "uProjectionMatrix").Mul(s.Vec(position, 1)))
}

// SetClipPosition moves a corner of the shape without using the camera. The
// position is a vector of 4. With 1 as its last number, x and y go from -1 to 1
// across the canvas, with y pointing up, and z goes from -1, near, to 1, far.
func (s *ShaderBuilder) SetClipPosition(position *Expr) {
	s.position = toKind("SetClipPosition", kindVec4, position)
}

// ---- Arithmetic ----

func (e *Expr) chain(method, operator string, values []any) *Expr {
	for _, v := range values {
		a, b := toNumeric(method, e), toNumeric(method, v)
		if a.kind != b.kind && a.kind != kindFloat && b.kind != kindFloat {
			shaderPanic("%s cannot combine %v and %v", method, a.kind, b.kind)
		}
		e = compute(max(a.kind, b.kind), "(%s "+operator+" %s)", a, b)
	}
	return e
}

// Add adds values.
func (e *Expr) Add(values ...any) *Expr { return e.chain("Add", "+", values) }

// Sub subtracts values.
func (e *Expr) Sub(values ...any) *Expr { return e.chain("Sub", "-", values) }

// Mul multiplies by values. A matrix can be multiplied by one vector, which
// transforms the vector.
func (e *Expr) Mul(values ...any) *Expr {
	if e.kind == kindMat3 || e.kind == kindMat4 {
		size := kindVec3
		if e.kind == kindMat4 {
			size = kindVec4
		}
		if len(values) != 1 {
			shaderPanic("Mul multiplies a matrix by one vector, got %d values", len(values))
		}
		return compute(size, "(%s * %s)", e, toKind("Mul with a matrix", size, values[0]))
	}
	return e.chain("Mul", "*", values)
}

// Div divides by values.
func (e *Expr) Div(values ...any) *Expr { return e.chain("Div", "/", values) }

// Neg returns the value with the opposite sign.
func (e *Expr) Neg() *Expr { return compute(toNumeric("Neg", e).kind, "(-%s)", e) }

// each applies a GLSL function to every part of the values.
func (e *Expr) each(method, function string, values ...any) *Expr {
	kind, args := widen(method, append([]any{e}, values...)...)
	return compute(kind, function+"(%s"+strings.Repeat(", %s", len(args)-1)+")", args...)
}

// Sin returns the sine.
func (e *Expr) Sin() *Expr { return e.each("Sin", "sin") }

// Cos returns the cosine.
func (e *Expr) Cos() *Expr { return e.each("Cos", "cos") }

// Atan2 returns the angle of the direction (x, e).
func (e *Expr) Atan2(x any) *Expr { return e.each("Atan2", "atan", x) }

// Abs returns the value without its sign.
func (e *Expr) Abs() *Expr { return e.each("Abs", "abs") }

// Sign returns -1, 0 or 1.
func (e *Expr) Sign() *Expr { return e.each("Sign", "sign") }

// Floor rounds down.
func (e *Expr) Floor() *Expr { return e.each("Floor", "floor") }

// Fract returns the part after the decimal point: e - Floor(e).
func (e *Expr) Fract() *Expr { return e.each("Fract", "fract") }

// Sqrt returns the square root.
func (e *Expr) Sqrt() *Expr { return e.each("Sqrt", "sqrt") }

// Exp returns e (2.718...) to the power of the value.
func (e *Expr) Exp() *Expr { return e.each("Exp", "exp") }

// Pow returns the value to the power of exponent. The value must not be negative.
func (e *Expr) Pow(exponent any) *Expr { return e.each("Pow", "pow", exponent) }

// Mod returns the remainder of a division, which has the sign of divisor.
func (e *Expr) Mod(divisor any) *Expr { return e.each("Mod", "mod", divisor) }

// Min returns the smaller value.
func (e *Expr) Min(other any) *Expr { return e.each("Min", "min", other) }

// Max returns the larger value.
func (e *Expr) Max(other any) *Expr { return e.each("Max", "max", other) }

// Clamp keeps the value between low and high.
func (e *Expr) Clamp(low, high any) *Expr { return e.each("Clamp", "clamp", low, high) }

// Mix goes from the value to other while amount goes from 0 to 1.
func (e *Expr) Mix(other, amount any) *Expr { return e.each("Mix", "mix", other, amount) }

// Step returns 0 if the value is less than edge, and 1 otherwise.
func (e *Expr) Step(edge any) *Expr {
	kind, args := widen("Step", edge, e)
	return compute(kind, "step(%s, %s)", args...)
}

// Smoothstep goes smoothly from 0 to 1 while the value goes from one number to
// another. from can be larger than to.
func (e *Expr) Smoothstep(from, to any) *Expr {
	// The smoothstep of GLSL is undefined if from is larger than to.
	_, args := widen("Smoothstep", e, from, to)
	t := args[0].Sub(args[1]).Div(args[2].Sub(args[1])).Clamp(0, 1)
	return t.Mul(t, toExpr(3).Sub(t.Mul(2)))
}

// ---- Vectors ----

// Length returns the length of a vector.
func (e *Expr) Length() *Expr {
	return compute(kindFloat, "length(%s)", toNumeric("Length", e))
}

// Distance returns the distance to another place.
func (e *Expr) Distance(other any) *Expr {
	_, args := widen("Distance", e, other)
	return compute(kindFloat, "distance(%s, %s)", args...)
}

// Normalize returns a vector with the same direction and the length 1.
func (e *Expr) Normalize() *Expr { return e.each("Normalize", "normalize") }

// Dot returns the dot product. For vectors of length 1, it tells how much they
// point in the same direction, from -1 to 1.
func (e *Expr) Dot(other *Expr) *Expr {
	_, args := widen("Dot", e, other)
	return compute(kindFloat, "dot(%s, %s)", args...)
}

// Cross returns the cross product, which stands upright on two vectors of 3.
func (e *Expr) Cross(other *Expr) *Expr {
	return compute(kindVec3, "cross(%s, %s)", toKind("Cross", kindVec3, e), toKind("Cross", kindVec3, other))
}

// Reflect returns the direction after bouncing off a surface that faces in the
// direction normal.
func (e *Expr) Reflect(normal *Expr) *Expr {
	return compute(toNumeric("Reflect", e).kind, "reflect(%s, %s)", e, toKind("Reflect", e.kind, normal))
}

// Rotate turns a vector of 2 by an angle in radians, from x toward y.
func (e *Expr) Rotate(angle any) *Expr {
	return compute(kindVec2, "p5goRotate(%s, %s)", toKind("Rotate", kindVec2, e), toKind("Rotate", kindFloat, angle))
}

// X returns the first number of a vector.
func (e *Expr) X() *Expr { return e.Swizzle("x") }

// Y returns the second number of a vector.
func (e *Expr) Y() *Expr { return e.Swizzle("y") }

// Z returns the third number of a vector.
func (e *Expr) Z() *Expr { return e.Swizzle("z") }

// W returns the fourth number of a vector, which is alpha for a color.
func (e *Expr) W() *Expr { return e.Swizzle("w") }

// XY returns the first two numbers of a vector.
func (e *Expr) XY() *Expr { return e.Swizzle("xy") }

// XZ returns the first and the third number of a vector.
func (e *Expr) XZ() *Expr { return e.Swizzle("xz") }

// XYZ returns the first three numbers of a vector.
func (e *Expr) XYZ() *Expr { return e.Swizzle("xyz") }

// RGB returns a color without its alpha. It is the same as XYZ.
func (e *Expr) RGB() *Expr { return e.Swizzle("xyz") }

// Swizzle returns the named parts of a vector in the given order, such as "yx".
func (e *Expr) Swizzle(parts string) *Expr {
	if len(parts) < 1 || len(parts) > 4 {
		shaderPanic("Swizzle needs 1 to 4 letters, got %q", parts)
	}
	if e.kind < kindVec2 || e.kind > kindVec4 {
		shaderPanic("cannot take %q of %v", parts, e.kind)
	}
	for _, p := range parts {
		if i := strings.IndexRune("xyzw", p); i < 0 || i >= int(e.kind) {
			shaderPanic("%v has no part %q", e.kind, string(p))
		}
	}
	return compute(exprKind(len(parts)), "%s."+parts, e)
}

// ---- Conditions ----

func (e *Expr) compare(method, operator string, other any) *Expr {
	return compute(kindBool, "(%s "+operator+" %s)", toKind(method, kindFloat, e), toKind(method, kindFloat, other))
}

// Less reports whether a number is less than another one.
func (e *Expr) Less(other any) *Expr { return e.compare("Less", "<", other) }

// Greater reports whether a number is greater than another one.
func (e *Expr) Greater(other any) *Expr { return e.compare("Greater", ">", other) }

// And reports whether both conditions are true.
func (e *Expr) And(other *Expr) *Expr {
	return compute(kindBool, "(%s && %s)", toKind("And", kindBool, e), toKind("And", kindBool, other))
}

// Or reports whether at least one of two conditions is true.
func (e *Expr) Or(other *Expr) *Expr {
	return compute(kindBool, "(%s || %s)", toKind("Or", kindBool, e), toKind("Or", kindBool, other))
}

// Not reports whether a condition is false.
func (e *Expr) Not() *Expr { return compute(kindBool, "(!%s)", toKind("Not", kindBool, e)) }

// If returns yes where the condition is true, and no elsewhere. If one of them
// takes long to compute, it is only computed where it is needed.
func (e *Expr) If(yes, no any) *Expr {
	toKind("If", kindBool, e)
	kind, args := widen("If", yes, no)
	return &Expr{kind: kind, op: opIf, text: "(%s ? %s : %s)", args: []*Expr{e, args[0], args[1]}}
}
