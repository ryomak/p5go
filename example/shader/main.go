package main

import (
	"math"

	"github.com/ryomak/p5go"
)

func main() {
	var planet *p5go.Shader

	p5go.Run("#container",
		p5go.Setup(func(c *p5go.Canvas) {
			c.CreateCanvas(480, 480, p5go.WEBGL)
			c.NoStroke()
			planet = c.BuildShader(func(s *p5go.ShaderBuilder) {
				time := s.UniformFloat(func() float64 { return float64(c.FrameCount()) / 60 })

				// The surface rises and falls like a slow sea.
				place := s.Position()
				wave := place.Y().Mul(9).Add(time).Sin().Mul(place.X().Mul(9).Sub(time).Sin())
				s.SetPosition(place.Add(s.Normal().Mul(wave, 0.06)))

				// Noise of three sizes makes land and water.
				land := s.Noise(place.Mul(3).Add(5)).Mul(0.55).
					Add(s.Noise(place.Mul(7)).Mul(0.3), s.Noise(place.Mul(15)).Mul(0.15))
				color := s.Vec(0.05, 0.25, 0.55).Mix(s.Vec(0.35, 0.75, 0.40), land.Smoothstep(0.48, 0.53))

				// The light comes from the upper left, and the edge glows.
				normal := s.CameraNormal()
				light := normal.Dot(s.Vec(-0.5, -0.6, 0.62)).Max(0).Mul(0.9).Add(0.15)
				edge := normal.Z().Abs().Neg().Add(1).Pow(3)
				s.SetColor(color.Mul(light).Add(s.Vec(0.4, 0.7, 1).Mul(edge)))
			})
		}),
		p5go.Draw(func(c *p5go.Canvas) {
			c.Background(6, 8, 20)
			c.RotateY(float64(c.FrameCount()) / 200)
			c.RotateX(math.Pi / 9)
			c.Shader(planet)
			c.Sphere(150, 96, 64)
		}),
	)
	select {}
}
