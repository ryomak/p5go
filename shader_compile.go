package p5go

import (
	"fmt"
	"strings"
)

// maxNesting limits how deeply one line of GLSL is nested. Browsers refuse
// expressions that are nested too deeply.
const maxNesting = 12

// shaderHelpers are added to a program that uses them. A helper comes after
// those that need it.
var shaderHelpers = []struct{ name, code string }{
	{"p5goNoise", `float p5goNoise(vec2 p) {
  vec2 i = floor(p), f = p - i;
  f = f * f * (3.0 - 2.0 * f);
  return mix(mix(p5goRandom(i), p5goRandom(i + vec2(1, 0)), f.x),
             mix(p5goRandom(i + vec2(0, 1)), p5goRandom(i + 1.0), f.x), f.y);
}
float p5goNoise(vec3 p) {
  vec3 i = floor(p), f = p - i;
  f = f * f * (3.0 - 2.0 * f);
  vec2 k = vec2(0, 1);
  return mix(mix(mix(p5goRandom(i), p5goRandom(i + k.yxx), f.x), mix(p5goRandom(i + k.xyx), p5goRandom(i + k.yyx), f.x), f.y),
             mix(mix(p5goRandom(i + k.xxy), p5goRandom(i + k.yxy), f.x), mix(p5goRandom(i + k.xyy), p5goRandom(i + 1.0), f.x), f.y), f.z);
}
`},
	{"p5goRandom", `float p5goRandom(vec2 p) { return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
float p5goRandom(vec3 p) { return fract(sin(dot(p, vec3(127.1, 311.7, 74.7))) * 43758.5453); }
`},
	{"p5goRotate", `vec2 p5goRotate(vec2 p, float a) { return mat2(cos(a), sin(a), -sin(a), cos(a)) * p; }
`},
}

// compiler holds what the two programs of a shader share.
type compiler struct {
	uniforms     []uniform
	uniformNames map[*Expr]string
	varyings     []*Expr
	varyingNames map[string]string // by attribute name or address
}

// stage is one of the two programs of a shader: vertex or fragment.
type stage struct {
	*compiler
	fragment bool
	declared map[string]bool
	header   strings.Builder
	body     strings.Builder
	uses     map[*Expr]int
	done     map[*Expr]term
	locals   int
}

// term is the GLSL code of an Expr.
type term struct {
	code    string
	nesting int
}

func (s *ShaderBuilder) compile() (vertex, fragment string, uniforms []uniform) {
	if s.color == nil {
		shaderPanic("SetColor was not called")
	}
	if s.position == nil {
		s.SetPosition(s.Position())
	}
	c := &compiler{uniformNames: map[*Expr]string{}, varyingNames: map[string]string{}}

	f := c.newStage(true)
	for _, e := range append([]*Expr{s.color}, s.discards...) {
		f.count(e)
	}
	for _, e := range s.discards {
		code := f.emit(e).code
		fmt.Fprintf(&f.body, "  if (%s) discard;\n", code)
	}
	color := f.emit(s.color).code
	fmt.Fprintf(&f.body, "  gl_FragColor = %s;\n", color)

	v := c.newStage(false)
	v.count(s.position)
	for _, e := range c.varyings {
		v.count(e)
	}
	for i, e := range c.varyings {
		name := fmt.Sprintf("v%d", i)
		v.declare("varying", e.kind, name)
		code := v.emit(e).code
		fmt.Fprintf(&v.body, "  %s = %s;\n", name, code)
	}
	position := v.emit(s.position).code
	fmt.Fprintf(&v.body, "  gl_Position = %s;\n", position)
	return v.source(), f.source(), c.uniforms
}

func (c *compiler) newStage(fragment bool) *stage {
	return &stage{compiler: c, fragment: fragment, declared: map[string]bool{}, uses: map[*Expr]int{}, done: map[*Expr]term{}}
}

func (s *stage) source() string {
	body := s.body.String()
	helpers := ""
	for _, h := range shaderHelpers {
		if strings.Contains(body+helpers, h.name+"(") {
			helpers = h.code + helpers
		}
	}
	return "precision highp float;\n" + s.header.String() + helpers + "void main() {\n" + body + "}\n"
}

func (s *stage) declare(qualifier string, kind exprKind, name string) {
	if !s.declared[name] {
		s.declared[name] = true
		fmt.Fprintf(&s.header, "%s %s %s;\n", qualifier, kind.glsl(), name)
	}
}

// resolve skips PerVertex in the vertex program, where it changes nothing.
func (s *stage) resolve(e *Expr) *Expr {
	for e.op == opPerVertex && !s.fragment {
		e = e.args[0]
	}
	return e
}

// inputs returns the values that a value is computed from in this stage.
func (s *stage) inputs(e *Expr) []*Expr {
	if e.op == opPerVertex {
		return nil // the vertex program computes it
	}
	args := make([]*Expr, len(e.args))
	for i, a := range e.args {
		args[i] = s.resolve(a)
	}
	return args
}

// count finds out how often each value is used in this stage.
func (s *stage) count(e *Expr) {
	e = s.resolve(e)
	s.uses[e]++
	if s.uses[e] == 1 {
		for _, a := range s.inputs(e) {
			s.count(a)
		}
	}
}

// emit returns the code of a value. Values that are used more than once are
// computed once and kept in a local variable.
func (s *stage) emit(e *Expr) term {
	e = s.resolve(e)
	if t, ok := s.done[e]; ok {
		return t
	}
	var t term
	switch e.op {
	case opLiteral:
		t.code = e.text
	case opBuiltin:
		s.declare("uniform", e.kind, e.text)
		t.code = e.text
	case opUniform:
		t.code = s.uniform(e)
		s.declare("uniform", e.kind, t.code)
	case opAttribute:
		if s.fragment {
			t.code = s.varying(e.text, e)
		} else {
			s.declare("attribute", e.kind, e.text)
			t.code = e.text
		}
	case opPerVertex:
		t.code = s.varying(fmt.Sprintf("%p", e), e)
	case opPixel:
		if !s.fragment {
			shaderPanic("PixelPosition can only be used for the color")
		}
		t.code = e.text
	case opIf:
		if code, ok := s.emitBranches(e); ok {
			t.code = code
			break
		}
		fallthrough
	default:
		codes := make([]any, len(e.args))
		for i, a := range e.args {
			arg := s.emit(a)
			codes[i] = arg.code
			t.nesting = max(t.nesting, arg.nesting+1)
		}
		t.code = fmt.Sprintf(e.text, codes...)
		if s.uses[e] > 1 || t.nesting > maxNesting {
			name := s.local()
			fmt.Fprintf(&s.body, "  %s %s = %s;\n", e.kind.glsl(), name, t.code)
			t = term{code: name}
		}
	}
	s.done[e] = t
	return t
}

func (s *stage) local() string {
	s.locals++
	return fmt.Sprintf("t%d", s.locals-1)
}

// minBranchCost is the cost from which on a branch gets an if statement.
const minBranchCost = 10

// emitBranches writes an if statement, so that only the needed one of two
// expensive branches is computed. It returns the variable with the result, or
// false if both branches are cheap.
func (s *stage) emitBranches(e *Expr) (string, bool) {
	args := s.inputs(e)
	yes, no := s.only(args[1]), s.only(args[2])
	if cost(yes) < minBranchCost && cost(no) < minBranchCost {
		return "", false
	}
	condition := s.emit(args[0]).code
	// What is also needed elsewhere has to be computed before the if statement.
	for _, branch := range [][]*Expr{yes, no} {
		inside := map[*Expr]bool{}
		for _, v := range branch {
			inside[v] = true
		}
		for _, v := range branch {
			for _, a := range s.inputs(v) {
				if !inside[a] {
					s.emit(a)
				}
			}
		}
	}
	if len(yes) == 0 {
		s.emit(args[1])
	}
	if len(no) == 0 {
		s.emit(args[2])
	}

	name := s.local()
	fmt.Fprintf(&s.body, "  %s %s;\n  if (%s) {\n", e.kind.glsl(), name, condition)
	fmt.Fprintf(&s.body, "  %s = %s;\n  } else {\n", name, s.emit(args[1]).code)
	fmt.Fprintf(&s.body, "  %s = %s;\n  }\n", name, s.emit(args[2]).code)
	return name, true
}

// only lists the values that nothing but one branch of an Expr.If needs.
func (s *stage) only(branch *Expr) []*Expr {
	var order []*Expr // every value comes after the ones it is computed from
	seen := map[*Expr]bool{}
	var visit func(e *Expr)
	visit = func(e *Expr) {
		if seen[e] {
			return
		}
		seen[e] = true
		for _, a := range s.inputs(e) {
			visit(a)
		}
		order = append(order, e)
	}
	visit(branch)

	inside := map[*Expr]int{branch: 1} // uses by values of the list
	var list []*Expr
	for i := len(order) - 1; i >= 0; i-- {
		e := order[i]
		if _, done := s.done[e]; done || inside[e] != s.uses[e] {
			continue
		}
		list = append(list, e)
		for _, a := range s.inputs(e) {
			inside[a]++
		}
	}
	return list
}

// cost estimates how long it takes to compute values.
func cost(values []*Expr) int {
	sum := 0
	for _, e := range values {
		switch {
		case e.op != opCompute && e.op != opIf:
		case strings.HasPrefix(e.text, "texture2D") || strings.HasPrefix(e.text, "p5go"):
			sum += minBranchCost
		default:
			sum++
		}
	}
	return sum
}

func (c *compiler) uniform(e *Expr) string {
	name, ok := c.uniformNames[e]
	if !ok {
		name = fmt.Sprintf("p%d", len(c.uniforms))
		c.uniformNames[e] = name
		c.uniforms = append(c.uniforms, uniform{name: name, value: e.read})
	}
	return name
}

// varying returns the name of a value that the vertex program hands over.
func (s *stage) varying(key string, e *Expr) string {
	name, ok := s.varyingNames[key]
	if !ok {
		name = fmt.Sprintf("v%d", len(s.varyings))
		s.varyingNames[key] = name
		s.varyings = append(s.varyings, e)
	}
	s.declare("varying", e.kind, name)
	return name
}
