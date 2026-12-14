package compiler

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"aproximity.dev/flow/internal/sysenv"
)

const (
	maxExprBytes = 1024
	maxExprNodes = 64
	maxExprDepth = 16
)

// exprValue is a typed result of a compile-time expression.
// Boolean values stay booleans. They are not stored as the strings "true" and "false"
// until a caller asks for an environment serialization.
type exprValue struct {
	kind string
	b    bool
	i    int64
	f    float64
	s    string
	list []string
}

func (v exprValue) truth() (bool, bool) {
	if v.kind != "bool" {
		return false, false
	}
	return v.b, true
}

func (v exprValue) serialize() (string, error) {
	switch v.kind {
	case "bool":
		if v.b {
			return "true", nil
		}
		return "false", nil
	case "int":
		return strconv.FormatInt(v.i, 10), nil
	case "float":
		return strconv.FormatFloat(v.f, 'f', -1, 64), nil
	case "string":
		return v.s, nil
	case "null":
		return "", fmt.Errorf("null")
	default:
		return "", fmt.Errorf("type")
	}
}

type exprEnv struct {
	inputs   map[string]exprValue
	matrix   map[string]exprValue
	steps    map[string]map[string]exprValue
	runtime  map[string]map[string]exprValue
	validate bool
}

// RuntimeCondition evaluates a step if against outputs that already exist.
// It is not used while a plan is compiled. Compile time still rejects steps.
func RuntimeCondition(expr string, outputs map[string]map[string]string) (bool, error) {
	return RuntimeConditionWith(expr, outputs, nil, nil, nil)
}

func RuntimeConditionWith(expr string, outputs map[string]map[string]string, runtime map[string]map[string]exprValue, inputs []ResolvedInput, matrix map[string]string) (bool, error) {
	env := exprEnv{steps: map[string]map[string]exprValue{}, runtime: runtime, inputs: map[string]exprValue{}, matrix: map[string]exprValue{}}
	for id, values := range outputs {
		env.steps[id] = map[string]exprValue{}
		for name, value := range values {
			env.steps[id][name] = exprValue{kind: "string", s: value}
		}
	}
	for _, item := range inputs {
		env.inputs[item.Name] = anyToExpr(item.Value)
	}
	for key, value := range matrix {
		env.matrix[key] = exprValue{kind: "string", s: value}
	}
	ok, _, err := evalBool(expr, env)
	return ok, err
}

type exprParser struct {
	src    string
	pos    int
	nodes  int
	depth  int
	env    exprEnv
	record bool
	refs   []string
}

func evalBool(src string, env exprEnv) (bool, int, error) {
	value, pos, err := evalExpr(src, env)
	if err != nil {
		return false, pos, err
	}
	ok, isBool := value.truth()
	if !isBool {
		return false, 1, fmt.Errorf("condition must be a boolean")
	}
	return ok, 0, nil
}

func evalExpr(src string, env exprEnv) (exprValue, int, error) {
	if len(src) > maxExprBytes {
		return exprValue{}, 1, fmt.Errorf("expression is too long")
	}
	p := &exprParser{src: src, env: env}
	value, err := p.parseOr()
	if err != nil {
		return exprValue{}, p.pos + 1, err
	}
	p.skip()
	if p.pos != len(p.src) {
		return exprValue{}, p.pos + 1, fmt.Errorf("unexpected %q", p.peekText())
	}
	return value, 0, nil
}

func (p *exprParser) parseOr() (exprValue, error) {
	left, err := p.parseAnd()
	if err != nil {
		return exprValue{}, err
	}
	for p.match("||") {
		right, err := p.parseAnd()
		if err != nil {
			return exprValue{}, err
		}
		lb, lok := left.truth()
		rb, rok := right.truth()
		if !lok || !rok {
			return exprValue{}, fmt.Errorf("|| expects booleans")
		}
		left = exprValue{kind: "bool", b: lb || rb}
	}
	return left, nil
}

func (p *exprParser) parseAnd() (exprValue, error) {
	left, err := p.parseEquality()
	if err != nil {
		return exprValue{}, err
	}
	for p.match("&&") {
		right, err := p.parseEquality()
		if err != nil {
			return exprValue{}, err
		}
		lb, lok := left.truth()
		rb, rok := right.truth()
		if !lok || !rok {
			return exprValue{}, fmt.Errorf("&& expects booleans")
		}
		left = exprValue{kind: "bool", b: lb && rb}
	}
	return left, nil
}

func (p *exprParser) parseEquality() (exprValue, error) {
	left, err := p.parseComparison()
	if err != nil {
		return exprValue{}, err
	}
	for {
		op := ""
		switch {
		case p.match("=="):
			op = "=="
		case p.match("!="):
			op = "!="
		default:
			return left, nil
		}
		right, err := p.parseComparison()
		if err != nil {
			return exprValue{}, err
		}
		eq, err := exprEqual(left, right)
		if err != nil {
			return exprValue{}, err
		}
		if op == "!=" {
			eq = !eq
		}
		left = exprValue{kind: "bool", b: eq}
	}
}

func (p *exprParser) parseComparison() (exprValue, error) {
	left, err := p.parseUnary()
	if err != nil {
		return exprValue{}, err
	}
	op := ""
	switch {
	case p.match(">="):
		op = ">="
	case p.match("<="):
		op = "<="
	case p.match(">"):
		op = ">"
	case p.match("<"):
		op = "<"
	default:
		return left, nil
	}
	right, err := p.parseUnary()
	if err != nil {
		return exprValue{}, err
	}
	cmp, err := exprCompare(left, right)
	if err != nil {
		return exprValue{}, err
	}
	ok := false
	switch op {
	case ">":
		ok = cmp > 0
	case "<":
		ok = cmp < 0
	case ">=":
		ok = cmp >= 0
	case "<=":
		ok = cmp <= 0
	}
	return exprValue{kind: "bool", b: ok}, nil
}

func (p *exprParser) parseUnary() (exprValue, error) {
	if p.match("!") {
		value, err := p.parseUnary()
		if err != nil {
			return exprValue{}, err
		}
		ok, isBool := value.truth()
		if !isBool {
			return exprValue{}, fmt.Errorf("! expects a boolean")
		}
		return exprValue{kind: "bool", b: !ok}, nil
	}
	return p.parsePrimary()
}

func (p *exprParser) parsePrimary() (exprValue, error) {
	if !p.enter() {
		return exprValue{}, fmt.Errorf("expression is too complex")
	}
	defer p.leave()
	p.skip()
	if p.pos >= len(p.src) {
		return exprValue{}, fmt.Errorf("expression ended early")
	}
	if p.match("(") {
		value, err := p.parseOr()
		if err != nil {
			return exprValue{}, err
		}
		if !p.match(")") {
			return exprValue{}, fmt.Errorf("missing )")
		}
		return value, nil
	}
	if p.src[p.pos] == '"' || p.src[p.pos] == '\'' {
		text, err := p.quoted()
		if err != nil {
			return exprValue{}, err
		}
		return exprValue{kind: "string", s: text}, nil
	}
	if p.src[p.pos] == '-' || (p.src[p.pos] >= '0' && p.src[p.pos] <= '9') {
		return p.number()
	}
	name, err := p.ident()
	if err != nil {
		return exprValue{}, err
	}
	if p.match("(") {
		return p.call(name)
	}
	switch name {
	case "true":
		return exprValue{kind: "bool", b: true}, nil
	case "false":
		return exprValue{kind: "bool", b: false}, nil
	case "null":
		return exprValue{kind: "null"}, nil
	}
	if !p.match(".") {
		return exprValue{}, fmt.Errorf("unknown value %q", name)
	}
	field, err := p.ident()
	if err != nil {
		return exprValue{}, err
	}
	if name == "steps" {
		if p.record {
			p.refs = append(p.refs, "steps."+field)
		}
		if p.env.steps == nil {
			if p.record {
				if !p.match(".") {
					return exprValue{}, fmt.Errorf("write steps.id.outputs.name")
				}
				if _, err := p.ident(); err != nil || !p.match(".") {
					return exprValue{}, fmt.Errorf("write steps.id.outputs.name")
				}
				if _, err := p.ident(); err != nil {
					return exprValue{}, fmt.Errorf("write steps.id.outputs.name")
				}
				return exprValue{kind: "null"}, nil
			}
			return exprValue{}, fmt.Errorf("steps is not available while the plan is compiled")
		}
		if !p.match(".") {
			return exprValue{}, fmt.Errorf("write steps.id.outputs.name")
		}
		section, err := p.ident()
		if err != nil || section != "outputs" || !p.match(".") {
			return exprValue{}, fmt.Errorf("write steps.id.outputs.name")
		}
		output, err := p.ident()
		if err != nil {
			return exprValue{}, err
		}
		if p.peek('.') {
			return exprValue{}, fmt.Errorf("write steps.id.outputs.name")
		}
		table := p.env.steps[field]
		value, ok := table[output]
		if !ok {
			return exprValue{}, fmt.Errorf("steps.%s.outputs.%s is not defined", field, output)
		}
		return value, nil
	}
	if p.peek('.') {
		return exprValue{}, fmt.Errorf("only one field is available")
	}
	return p.lookup(name, field)
}

func (p *exprParser) call(name string) (exprValue, error) {
	var args []exprValue
	p.skip()
	if !p.peek(')') {
		for {
			arg, err := p.parseOr()
			if err != nil {
				return exprValue{}, err
			}
			args = append(args, arg)
			if p.match(")") {
				break
			}
			if !p.match(",") {
				return exprValue{}, fmt.Errorf("missing ,")
			}
		}
	} else if !p.match(")") {
		return exprValue{}, fmt.Errorf("missing )")
	}
	switch name {
	case "contains":
		if len(args) != 2 {
			return exprValue{}, fmt.Errorf("contains expects 2 arguments")
		}
		switch args[0].kind {
		case "list":
			if args[1].kind != "string" {
				return exprValue{}, fmt.Errorf("contains expects a string element")
			}
			for _, item := range args[0].list {
				if item == args[1].s {
					return exprValue{kind: "bool", b: true}, nil
				}
			}
			return exprValue{kind: "bool", b: false}, nil
		case "string":
			if args[1].kind != "string" {
				return exprValue{}, fmt.Errorf("contains expects a string")
			}
			return exprValue{kind: "bool", b: strings.Contains(args[0].s, args[1].s)}, nil
		default:
			return exprValue{}, fmt.Errorf("contains expects a list or a string")
		}
	case "starts_with":
		if len(args) != 2 || args[0].kind != "string" || args[1].kind != "string" {
			return exprValue{}, fmt.Errorf("starts_with expects 2 strings")
		}
		return exprValue{kind: "bool", b: strings.HasPrefix(args[0].s, args[1].s)}, nil
	case "ends_with":
		if len(args) != 2 || args[0].kind != "string" || args[1].kind != "string" {
			return exprValue{}, fmt.Errorf("ends_with expects 2 strings")
		}
		return exprValue{kind: "bool", b: strings.HasSuffix(args[0].s, args[1].s)}, nil
	case "coalesce":
		if len(args) < 2 || len(args) > 8 {
			return exprValue{}, fmt.Errorf("coalesce expects 2 to 8 arguments")
		}
		for _, arg := range args {
			if arg.kind != "null" {
				return arg, nil
			}
		}
		return exprValue{kind: "null"}, nil
	case "join":
		if len(args) != 2 || args[0].kind != "list" || args[1].kind != "string" {
			return exprValue{}, fmt.Errorf("join expects a list and a separator")
		}
		return exprValue{kind: "string", s: strings.Join(args[0].list, args[1].s)}, nil
	case "format":
		if len(args) < 1 || len(args) > 8 || args[0].kind != "string" {
			return exprValue{}, fmt.Errorf("format expects a pattern and up to 7 values")
		}
		return formatValue(args[0].s, args[1:])
	default:
		return exprValue{}, fmt.Errorf("unknown function %q", name)
	}
}

func formatValue(pattern string, args []exprValue) (exprValue, error) {
	var b strings.Builder
	next := 0
	for i := 0; i < len(pattern); i++ {
		if pattern[i] == '{' && i+1 < len(pattern) && pattern[i+1] == '}' {
			if next >= len(args) {
				return exprValue{}, fmt.Errorf("format is missing a value")
			}
			text, err := args[next].serialize()
			if err != nil {
				return exprValue{}, fmt.Errorf("format cannot insert %s", args[next].kind)
			}
			b.WriteString(text)
			next++
			i++
			continue
		}
		b.WriteByte(pattern[i])
	}
	if next != len(args) {
		return exprValue{}, fmt.Errorf("format has an unused value")
	}
	return exprValue{kind: "string", s: b.String()}, nil
}

func (p *exprParser) lookup(root, field string) (exprValue, error) {
	if p.record {
		p.refs = append(p.refs, root+"."+field)
	}
	switch root {
	case "inputs":
		return lookupTable(p.env.inputs, root, field)
	case "matrix":
		return lookupTable(p.env.matrix, root, field)
	case "git", "run", "project", "job", "environment", "runner", "actor":
		if !sysenvField(root, field) {
			return exprValue{}, fmt.Errorf("%s.%s is not defined", root, field)
		}
		if table := p.env.runtime[root]; table != nil {
			value, ok := table[field]
			if !ok {
				return exprValue{}, fmt.Errorf("%s.%s is not defined", root, field)
			}
			return value, nil
		}
		if p.env.validate {
			return exprValue{kind: "null"}, nil
		}
		return exprValue{}, fmt.Errorf("%s is known when the run is admitted, not while the graph is built", root)
	case "secrets", "env", "trigger", "pipeline", "needs", "vars":
		return exprValue{}, fmt.Errorf("%s is not available while the plan is compiled", root)
	default:
		return exprValue{}, fmt.Errorf("unknown context %q", root)
	}
}

func lookupTable(table map[string]exprValue, root, field string) (exprValue, error) {
	value, ok := table[field]
	if !ok {
		return exprValue{}, fmt.Errorf("%s.%s is not defined", root, field)
	}
	return value, nil
}

func (p *exprParser) quoted() (string, error) {
	quote := p.src[p.pos]
	p.pos++
	var b strings.Builder
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch == quote {
			p.pos++
			if !utf8.ValidString(b.String()) {
				return "", fmt.Errorf("invalid text")
			}
			return b.String(), nil
		}
		if ch == '\\' {
			if p.pos+1 >= len(p.src) {
				return "", fmt.Errorf("bad escape")
			}
			switch p.src[p.pos+1] {
			case '\\', '\'', '"':
				b.WriteByte(p.src[p.pos+1])
			case 'n':
				b.WriteByte('\n')
			default:
				return "", fmt.Errorf("bad escape")
			}
			p.pos += 2
			continue
		}
		if ch == '\n' || ch == '\r' {
			return "", fmt.Errorf("a string cannot cross a line")
		}
		b.WriteByte(ch)
		p.pos++
	}
	return "", fmt.Errorf("unterminated string")
}

func (p *exprParser) number() (exprValue, error) {
	start := p.pos
	if p.pos < len(p.src) && p.src[p.pos] == '-' {
		p.pos++
	}
	sawDigit := false
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		sawDigit = true
		p.pos++
	}
	float := false
	if p.pos < len(p.src) && p.src[p.pos] == '.' {
		float = true
		p.pos++
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			sawDigit = true
			p.pos++
		}
	}
	if !sawDigit {
		return exprValue{}, fmt.Errorf("expected a number")
	}
	text := p.src[start:p.pos]
	if float {
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return exprValue{}, fmt.Errorf("expected a number")
		}
		return exprValue{kind: "float", f: parsed}, nil
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return exprValue{}, fmt.Errorf("expected an integer")
	}
	return exprValue{kind: "int", i: parsed}, nil
}

func (p *exprParser) ident() (string, error) {
	p.skip()
	if p.pos >= len(p.src) {
		return "", fmt.Errorf("expected a name")
	}
	start := p.pos
	ch := p.src[p.pos]
	if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '_') {
		return "", fmt.Errorf("unexpected %q", p.peekText())
	}
	p.pos++
	for p.pos < len(p.src) {
		ch = p.src[p.pos]
		if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' {
			p.pos++
			continue
		}
		break
	}
	return p.src[start:p.pos], nil
}

func (p *exprParser) match(lit string) bool {
	p.skip()
	if strings.HasPrefix(p.src[p.pos:], lit) {
		// Do not treat "==" as two "=" comparisons. Callers pass the full operator.
		p.pos += len(lit)
		return true
	}
	return false
}

func (p *exprParser) peek(ch byte) bool {
	p.skip()
	return p.pos < len(p.src) && p.src[p.pos] == ch
}

func (p *exprParser) peekText() string {
	p.skip()
	if p.pos >= len(p.src) {
		return "end"
	}
	end := p.pos + 1
	if end < len(p.src) {
		end++
	}
	return p.src[p.pos:end]
}

func (p *exprParser) skip() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *exprParser) enter() bool {
	p.nodes++
	p.depth++
	if p.nodes > maxExprNodes || p.depth > maxExprDepth {
		return false
	}
	return true
}

func (p *exprParser) leave() { p.depth-- }

func exprEqual(left, right exprValue) (bool, error) {
	if left.kind == "null" || right.kind == "null" {
		return left.kind == right.kind, nil
	}
	if left.kind == "int" && right.kind == "float" {
		return float64(left.i) == right.f, nil
	}
	if left.kind == "float" && right.kind == "int" {
		return left.f == float64(right.i), nil
	}
	if left.kind != right.kind {
		return false, nil
	}
	switch left.kind {
	case "bool":
		return left.b == right.b, nil
	case "int":
		return left.i == right.i, nil
	case "float":
		return left.f == right.f, nil
	case "string":
		return left.s == right.s, nil
	case "list":
		if len(left.list) != len(right.list) {
			return false, nil
		}
		for i := range left.list {
			if left.list[i] != right.list[i] {
				return false, nil
			}
		}
		return true, nil
	default:
		return false, fmt.Errorf("cannot compare %s", left.kind)
	}
}

func exprCompare(left, right exprValue) (int, error) {
	if left.kind == "null" || right.kind == "null" {
		return 0, fmt.Errorf("null can only be compared with == or !=")
	}
	lf, lok := asFloat(left)
	rf, rok := asFloat(right)
	if lok && rok {
		switch {
		case lf < rf:
			return -1, nil
		case lf > rf:
			return 1, nil
		default:
			return 0, nil
		}
	}
	if left.kind == "string" && right.kind == "string" {
		return strings.Compare(left.s, right.s), nil
	}
	return 0, fmt.Errorf("cannot compare %s and %s", left.kind, right.kind)
}

func asFloat(v exprValue) (float64, bool) {
	switch v.kind {
	case "int":
		return float64(v.i), true
	case "float":
		return v.f, true
	default:
		return 0, false
	}
}

// interpolate resolves ${{ }} in a plan string. The result is data, not a shell fragment.
func interpolate(src string, env exprEnv) (string, error) {
	if strings.Contains(src, "${{") && strings.Count(src, "${{") > 16 {
		return "", fmt.Errorf("too many expressions")
	}
	var b strings.Builder
	for i := 0; i < len(src); {
		start := strings.Index(src[i:], "${{")
		if start < 0 {
			b.WriteString(src[i:])
			break
		}
		b.WriteString(src[i : i+start])
		rest := src[i+start+3:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return "", fmt.Errorf("missing }}")
		}
		value, _, err := evalExpr(strings.TrimSpace(rest[:end]), env)
		if err != nil {
			return "", err
		}
		text, err := value.serialize()
		if err != nil {
			return "", fmt.Errorf("the value cannot be placed in text")
		}
		b.WriteString(text)
		i += start + 3 + end + 2
	}
	return b.String(), nil
}

func sysenvField(root, field string) bool { return sysenv.FieldKnown(root, field) }

func templateBodies(src string) []string {
	var out []string
	for {
		start := strings.Index(src, "${{")
		if start < 0 {
			return out
		}
		rest := src[start+3:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return out
		}
		out = append(out, strings.TrimSpace(rest[:end]))
		src = rest[end+2:]
	}
}

func expressionRefs(src string, env exprEnv) ([]string, error) {
	env.validate = true
	p := &exprParser{src: src, env: env, record: true}
	if _, err := p.parseOr(); err != nil {
		return nil, err
	}
	p.skip()
	if p.pos != len(p.src) {
		return nil, fmt.Errorf("unexpected %q", p.peekText())
	}
	return p.refs, nil
}

func runtimeRef(ref string) (delayed bool, runtime bool) {
	root, field, _ := strings.Cut(ref, ".")
	switch root {
	case "git", "run", "project", "environment", "actor", "runner", "job":
		runtime = true
	case "steps":
		return true, true
	}
	if root == "runner" || (root == "job" && (field == "id" || field == "attempt")) {
		delayed = true
	}
	return delayed, runtime
}

// bindTemplate substitutes compile-time expressions and leaves run facts in place.
// final substitutes every remaining expression. Null becomes an empty string only then.
func bindTemplate(src string, env exprEnv, final bool) (string, error) {
	if !strings.Contains(src, "${{") {
		return src, nil
	}
	if strings.Count(src, "${{") > 16 {
		return "", fmt.Errorf("too many expressions")
	}
	var b strings.Builder
	for i := 0; i < len(src); {
		start := strings.Index(src[i:], "${{")
		if start < 0 {
			b.WriteString(src[i:])
			break
		}
		b.WriteString(src[i : i+start])
		rest := src[i+start+3:]
		end := strings.Index(rest, "}}")
		if end < 0 {
			return "", fmt.Errorf("missing }}")
		}
		body := strings.TrimSpace(rest[:end])
		refs, err := expressionRefs(body, env)
		if err != nil {
			return "", err
		}
		delayed, runtime, stepOutput := false, false, false
		for _, ref := range refs {
			nextDelayed, nextRuntime := runtimeRef(ref)
			delayed = delayed || nextDelayed
			runtime = runtime || nextRuntime
			stepOutput = stepOutput || strings.HasPrefix(ref, "steps.")
		}
		// Step outputs are filled by the executor after earlier steps run.
		// Grant-time substitution must leave that expression intact.
		if stepOutput || !final && (delayed || runtime) {
			b.WriteString(src[i+start : i+start+3+end+2])
			i += start + 3 + end + 2
			continue
		}
		value, _, err := evalExpr(body, env)
		if err != nil {
			return "", err
		}
		text, err := value.serialize()
		if err != nil {
			if final && value.kind == "null" {
				text = ""
			} else {
				return "", fmt.Errorf("the value cannot be placed in text")
			}
		}
		b.WriteString(text)
		i += start + 3 + end + 2
	}
	return b.String(), nil
}

// conditionUsesRuntime reports whether a job or step condition must wait for the run.
// delayed is true when it reads runner identity, the job id, the attempt, or a step output.
func conditionUsesRuntime(src string, env exprEnv) (runtime, delayed bool, err error) {
	refs, err := expressionRefs(src, env)
	if err != nil {
		return false, false, err
	}
	for _, ref := range refs {
		nextDelayed, nextRuntime := runtimeRef(ref)
		delayed = delayed || nextDelayed
		runtime = runtime || nextRuntime
	}
	return runtime, delayed, nil
}
