package p5go

import (
	"fmt"
	"syscall/js"
)

// Shader is a program that runs on the graphics card and places and colors
// shapes. Create one with BuildShader (written in Go) or CreateShader (written
// in GLSL), and draw with it by passing it to Canvas.Shader. Shaders require
// the WEBGL renderer.
type Shader struct {
	value    js.Value
	uniforms []uniform
}

type uniform struct {
	name  string
	value func() any
	last  any // the value that the graphics card has
}

// CreateShader creates a shader from GLSL source code. Its uniforms are set
// with SetUniform. See BuildShader for writing a shader in Go instead.
func (c *Canvas) CreateShader(vertex, fragment string) *Shader {
	value := c.p5Instance.Call("createShader", vertex, fragment)
	// p5 takes textures away after every shape, so that only the first shape
	// drawn with the shader would have them. Let the shader keep them.
	value.Set("unbindTextures", global.Get("Function").New())
	return &Shader{value: value}
}

// BuildShader creates a shader from Go code. build runs once and describes how
// to compute the color of a pixel and, optionally, the position of a corner.
// Uniforms are Go functions that are called again whenever the shader is
// passed to Canvas.Shader.
//
//	waves := c.BuildShader(func(s *p5go.ShaderBuilder) {
//		time := s.UniformFloat(func() float64 { return float64(c.FrameCount()) / 60 })
//		at := s.TexCoord()
//		wave := at.X().Mul(20).Add(time).Sin().Mul(0.5).Add(0.5)
//		s.SetColor(s.Vec(wave, at.Y(), 1))
//	})
//
// It panics if the description is not valid, for example if it adds vectors of
// different sizes.
func (c *Canvas) BuildShader(build func(s *ShaderBuilder)) *Shader {
	s := &ShaderBuilder{}
	build(s)
	vertex, fragment, uniforms := s.compile()
	shader := c.CreateShader(vertex, fragment)
	shader.uniforms = uniforms
	return shader
}

// Shader makes the following shapes use a shader. It also reads the current
// values of the uniforms of a shader made with BuildShader, so call it again
// after they change.
func (c *Canvas) Shader(s *Shader) {
	c.p5Instance.Call("shader", s.value)
	for i := range s.uniforms {
		u := &s.uniforms[i]
		if value := u.value(); !sameValue(u.last, value) {
			s.SetUniform(u.name, value)
			u.last = value
		}
	}
}

// sameValue reports whether a uniform still has the same value. Sending values
// is slow, and a sketch may call Canvas.Shader for hundreds of shapes.
func sameValue(a, b any) bool {
	switch b := b.(type) {
	case float64, bool, [2]float64, [3]float64, [4]float64, [9]float64, [16]float64, *Canvas:
		return a == b
	case js.Value:
		a, ok := a.(js.Value)
		return ok && a.Equal(b)
	}
	return false
}

// ResetShader makes the following shapes use the shaders of p5 again.
func (c *Canvas) ResetShader() {
	c.p5Instance.Call("resetShader")
}

// SetUniform sets a uniform of a shader made with CreateShader. value can be a
// number, a bool, a slice or an array of float64, a graphics buffer made with
// CreateGraphics, or a js.Value such as an image. Call Canvas.Shader first.
func (s *Shader) SetUniform(name string, value any) {
	v := uniformValue(value)
	if v.IsUndefined() || v.IsNull() {
		return // such as an image that does not exist yet
	}
	s.value.Call("setUniform", name, v)
}

func uniformValue(value any) js.Value {
	switch v := value.(type) {
	case *Canvas:
		if v == nil {
			return js.Undefined()
		}
		return v.p5Instance
	case []float64:
		return numbers(v)
	case [2]float64:
		return numbers(v[:])
	case [3]float64:
		return numbers(v[:])
	case [4]float64:
		return numbers(v[:])
	case [9]float64:
		return numbers(v[:])
	case [16]float64:
		return numbers(v[:])
	case js.Value, bool, float64, float32, int, []any:
		return js.ValueOf(v)
	}
	panic(fmt.Sprintf("p5go: a uniform cannot be a %T", value))
}

func numbers(values []float64) js.Value {
	list := make([]any, len(values))
	for i, v := range values {
		list[i] = v
	}
	return js.ValueOf(list)
}
