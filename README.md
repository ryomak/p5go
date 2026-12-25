# p5go

[![Go Reference](https://pkg.go.dev/badge/github.com/ryomak/p5go.svg)](https://pkg.go.dev/github.com/ryomak/p5go)
[![Go Version](https://img.shields.io/github/go-mod/go-version/ryomak/p5go)](https://go.dev/)

Go wrapper for [p5.js](https://p5js.org/) - Create interactive graphics and animations in Go that run in the browser via WebAssembly.

Inspired by [p5rb](https://github.com/ongaeshi/p5rb).

## Installation

```bash
go get github.com/ryomak/p5go
```

**Requirements:** Go 1.22+

## Quick Start

```go
package main

import "github.com/ryomak/p5go"

func main() {
	p5go.Run("#container",
		p5go.Setup(func(c *p5go.Canvas) {
			c.CreateCanvas(400, 400)
		}),
		p5go.Draw(func(c *p5go.Canvas) {
			c.Background(220)
			c.Fill(255, 0, 0)
			c.Circle(200, 200, 50)
		}),
	)
	select {}
}
```

Build and run:

```bash
GOOS=js GOARCH=wasm go build -o main.wasm
# Serve with any HTTP server
```

## Examples

See the [examples directory](example/) for more:

- [Simple](example/simple/) - Basic shapes and drawing
- [Playground](example/playground/) - Interactive animation with mouse events
- [Solar System](example/solar_system/) - 3D spheres with `PointLight` + `SpecularMaterial`
- [Wireframe Sphere](example/wireframe_sphere/) - Stroke-only `Sphere` and `Torus` in WEBGL
- [Shader](example/shader/) - A planet whose shader is written in Go

## Features

- Drawing: shapes, text, images, custom paths
- 3D primitives in WEBGL mode: `Box`, `Sphere`, `Ellipsoid`, `Cylinder`, `Cone`, `Plane`, `Torus`
- Lighting & materials: `AmbientLight`, `DirectionalLight`, `PointLight`, `SpotLight`, `AmbientMaterial`, `SpecularMaterial`, `EmissiveMaterial`, `NormalMaterial`, `Shininess`
- Camera control: `Camera`, `Perspective`, `Ortho`, `OrbitControl`
- Shaders: written in Go with `BuildShader`, or in GLSL with `CreateShader`
- Styling: colors, strokes, fills, transformations
- Events: mouse and keyboard input
- Export: save as image or animated GIF
- Graphics buffers for layered compositions

## API

For the complete API reference, see [pkg.go.dev](https://pkg.go.dev/github.com/ryomak/p5go).

Common methods:

```go
// Canvas
c.CreateCanvas(width, height)
c.Background(r, g, b)

// Shapes
c.Circle(x, y, diameter)
c.Rect(x, y, w, h)
c.Line(x1, y1, x2, y2)

// Styling
c.Fill(r, g, b)
c.Stroke(r, g, b)
c.StrokeWeight(weight)

// Transform
c.Translate(x, y)
c.Rotate(angle)
c.Push() / c.Pop()

// Events
p5go.MousePressed(handler)
p5go.KeyPressed(handler)

// Export
c.SaveCanvas(filename, ext)
c.SaveGif(filename, seconds)

// 3D (requires WEBGL renderer: c.CreateCanvas(w, h, p5go.WEBGL))
c.Sphere(50)
c.Cylinder(40, 100)
c.Cone(40, 80)
c.Torus(120, 20)
c.Plane(200, 200)

c.AmbientLight(40)
c.PointLight(255, 240, 200, 0, 0, 0)
c.SpecularMaterial(220, 120, 80)
c.Shininess(40)
```

## Shaders

A shader computes the color of every pixel on the graphics card. `BuildShader` lets you write one in Go, without GLSL:

```go
var waves *p5go.Shader

// in Setup, after c.CreateCanvas(400, 400, p5go.WEBGL)
waves = c.BuildShader(func(s *p5go.ShaderBuilder) {
	time := s.UniformFloat(func() float64 { return float64(c.FrameCount()) / 60 })
	at := s.TexCoord() // from 0 to 1 across the shape
	wave := at.X().Mul(20).Add(time).Sin().Mul(0.5).Add(0.5)
	s.SetColor(s.Vec(wave, at.Y(), 1))
})

// in Draw
c.Shader(waves)
c.Plane(300, 300)
```

- The function runs once. It records the calculation, which p5go translates into GLSL. Go loops and helper functions work; for a decision that depends on the pixel, use `condition.If(yes, no)` instead of a Go `if`.
- Uniforms are Go functions. `c.Shader` calls them again, so there is no `setUniform`.
- `SetPosition` moves the corners of a shape. Values used for both the position and the color are handed over automatically.
- `Noise`, `Random` and `Rotate` are built in.
- Loops that end early, such as ray marching, need GLSL: use `c.CreateShader(vertex, fragment)` and `shader.SetUniform(name, value)`.

## Contributing

Pull requests are welcome! Many p5.js features are still being added.

## Resources

- [p5.js Reference](https://p5js.org/reference/)
- [Go WebAssembly](https://github.com/golang/go/wiki/WebAssembly)
