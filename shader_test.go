//go:build js && wasm

package p5go

import (
	"strings"
	"syscall/js"
	"testing"
)

func compileShader(build func(s *ShaderBuilder)) (vertex, fragment string, uniforms []uniform) {
	s := &ShaderBuilder{}
	build(s)
	return s.compile()
}

func TestShaderSource(t *testing.T) {
	vertex, fragment, uniforms := compileShader(func(s *ShaderBuilder) {
		time := s.UniformFloat(func() float64 { return 1.5 })
		at := s.TexCoord()
		wave := at.X().Mul(20).Add(time).Sin()
		s.SetColor(s.Vec(wave, wave, 1))
	})
	wantVertex := `precision highp float;
varying vec2 v0;
attribute vec2 aTexCoord;
uniform mat4 uProjectionMatrix;
uniform mat4 uModelViewMatrix;
attribute vec3 aPosition;
void main() {
  v0 = aTexCoord;
  gl_Position = (uProjectionMatrix * vec4((uModelViewMatrix * vec4(aPosition, 1.0)).xyz, 1.0));
}
`
	wantFragment := `precision highp float;
varying vec2 v0;
uniform float p0;
void main() {
  float t0 = sin(((v0.x * 20.0) + p0));
  gl_FragColor = vec4(vec3(t0, t0, 1.0), 1.0);
}
`
	if vertex != wantVertex {
		t.Errorf("vertex program:\n%s\nwant:\n%s", vertex, wantVertex)
	}
	if fragment != wantFragment {
		t.Errorf("fragment program:\n%s\nwant:\n%s", fragment, wantFragment)
	}
	if len(uniforms) != 1 || uniforms[0].name != "p0" || uniforms[0].value() != 1.5 {
		t.Errorf("uniforms = %v", uniforms)
	}
}

func TestShaderPerVertexIsComputedOnce(t *testing.T) {
	vertex, fragment, _ := compileShader(func(s *ShaderBuilder) {
		bend := s.PerVertex(s.Position().X().Sin())
		s.SetPosition(s.Position().Add(bend))
		s.SetColor(bend)
	})
	if n := strings.Count(vertex, "sin("); n != 1 {
		t.Errorf("sin is computed %d times in the vertex program:\n%s", n, vertex)
	}
	if strings.Contains(fragment, "sin(") {
		t.Errorf("sin is computed in the fragment program:\n%s", fragment)
	}
}

func TestShaderHelpersAreAddedInOrder(t *testing.T) {
	_, fragment, _ := compileShader(func(s *ShaderBuilder) { s.SetColor(s.Noise(s.TexCoord())) })
	random, noise := strings.Index(fragment, "float p5goRandom("), strings.Index(fragment, "float p5goNoise(")
	if random < 0 || noise < random {
		t.Errorf("Noise needs Random before it:\n%s", fragment)
	}
	_, fragment, _ = compileShader(func(s *ShaderBuilder) { s.SetColor(1) })
	if strings.Contains(fragment, "p5go") {
		t.Errorf("unused helpers:\n%s", fragment)
	}
}

func TestShaderLongExpressionsAreSplit(t *testing.T) {
	_, fragment, _ := compileShader(func(s *ShaderBuilder) {
		sum := s.TexCoord().X()
		for i := 0; i < 500; i++ {
			sum = sum.Add(i)
		}
		s.SetColor(sum)
	})
	for _, line := range strings.Split(fragment, "\n") {
		if strings.Count(line, "(") > maxNesting+5 {
			t.Fatalf("nested too deeply: %s", line)
		}
	}
}

func TestShaderExpensiveBranchesAreLazy(t *testing.T) {
	_, fragment, _ := compileShader(func(s *ShaderBuilder) {
		at := s.TexCoord()
		shared := at.Mul(3).Floor()
		clouds := s.Noise(at.Add(shared)).Add(s.Noise(at.Mul(2)))
		s.SetColor(at.X().Less(0.5).If(clouds, shared.X()))
	})
	want := `void main() {
  vec2 t0 = floor((v0 * 3.0));
  float t1;
  if ((v0.x < 0.5)) {
  t1 = (p5goNoise((v0 + t0)) + p5goNoise((v0 * 2.0)));
  } else {
  t1 = t0.x;
  }
  gl_FragColor = vec4(vec3(t1), 1.0);
}
`
	if !strings.HasSuffix(fragment, want) {
		t.Errorf("fragment program:\n%s\nwant the end:\n%s", fragment, want)
	}
}

func TestShaderValuesNeededElsewhereComeBeforeTheBranch(t *testing.T) {
	_, fragment, _ := compileShader(func(s *ShaderBuilder) {
		at := s.TexCoord()
		noise := s.Noise(at)
		branch := at.X().Less(0.5).If(noise.Add(s.Noise(at.Mul(2))), 0)
		s.SetColor(branch.Add(noise))
	})
	if use, branch := strings.Index(fragment, "= p5goNoise(v0)"), strings.Index(fragment, "if ("); use < 0 || use > branch {
		t.Errorf("the shared noise is not computed first:\n%s", fragment)
	}
}

func TestSameValue(t *testing.T) {
	object := js.Global().Get("Object").New()
	for _, v := range []any{1.5, true, [3]float64{1, 2, 3}, object} {
		if !sameValue(v, v) || sameValue(nil, v) || sameValue(v, 7.0) {
			t.Errorf("sameValue is wrong for %v", v)
		}
	}
	if list := []any{1}; sameValue(list, list) {
		t.Error("a slice can change without notice")
	}
}

func TestShaderNumbers(t *testing.T) {
	for value, want := range map[any]string{1: "1.0", 0.5: "0.5", -2: "(-2.0)", 1e-7: "1e-07", 1e21: "1e+21"} {
		if got := toExpr(value).text; got != want {
			t.Errorf("%v becomes %s, want %s", value, got, want)
		}
	}
}

func TestShaderMistakesPanic(t *testing.T) {
	for want, build := range map[string]func(s *ShaderBuilder){
		"SetColor was not called": func(s *ShaderBuilder) {},
		"Add cannot combine a vector of 2 and a vector of 3": func(s *ShaderBuilder) {
			s.TexCoord().Add(s.Position())
		},
		`a vector of 2 has no part "z"`:           func(s *ShaderBuilder) { s.TexCoord().Z() },
		"expected an *Expr or a number":           func(s *ShaderBuilder) { s.TexCoord().Mul("2") },
		"Vec needs 2 to 4 numbers, got 5":         func(s *ShaderBuilder) { s.Vec(s.Position(), s.TexCoord()) },
		"If needs a condition, got a number":      func(s *ShaderBuilder) { s.TexCoord().X().If(1, 0) },
		"PixelPosition can only be used":          func(s *ShaderBuilder) { s.SetColor(s.PerVertex(s.PixelPosition().X())) },
		"SetPosition needs a vector of 3, got a ": func(s *ShaderBuilder) { s.SetPosition(s.TexCoord()) },
	} {
		func() {
			defer func() {
				if got, _ := recover().(string); !strings.Contains(got, want) {
					t.Errorf("panic %q, want %q", got, want)
				}
			}()
			compileShader(build)
		}()
	}
}
