package domain

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/zhoujian/go-react-admin/server/internal/shared/apperr"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

var seqCounter uint64

func init() {
	seqCounter = uint64(time.Now().UnixNano() / 1e6 % 1000)
}

// ValidateExprSyntax ensures expressions only use pure sandboxed AST nodes.
func ValidateExprSyntax(exprStr string) error {
	node, err := parser.ParseExpr(exprStr)
	if err != nil {
		return err
	}
	return checkSafeAST(node)
}

func checkSafeAST(n ast.Node) error {
	if n == nil {
		return nil
	}
	switch x := n.(type) {
	case *ast.BasicLit, *ast.Ident:
		return nil
	case *ast.ParenExpr:
		return checkSafeAST(x.X)
	case *ast.UnaryExpr:
		if x.Op != token.NOT && x.Op != token.SUB && x.Op != token.ADD {
			return fmt.Errorf("unsupported unary operator %s", x.Op)
		}
		return checkSafeAST(x.X)
	case *ast.BinaryExpr:
		switch x.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM,
			token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ,
			token.LAND, token.LOR:
			if err := checkSafeAST(x.X); err != nil {
				return err
			}
			return checkSafeAST(x.Y)
		default:
			return fmt.Errorf("unsupported binary operator %s", x.Op)
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == "principal" {
			return nil
		}
		return fmt.Errorf("selector only allowed on principal.*")
	case *ast.CallExpr:
		fn, ok := x.Fun.(*ast.Ident)
		if !ok {
			return fmt.Errorf("only whitelisted function names may be called")
		}
		switch fn.Name {
		case "now", "today", "uuid", "seq", "len", "contains", "matches", "in", "isEmpty":
		default:
			return fmt.Errorf("function %q is not whitelisted in sandbox", fn.Name)
		}
		for _, arg := range x.Args {
			if err := checkSafeAST(arg); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("disallowed expression construct %T", n)
	}
}

// PrepareAndValidateRecord applies default_expr on create, normalizes/coerces field types,
// checks constraints (required, min, max, pattern, enum), and runs sandboxed validation rules.
func PrepareAndValidateRecord(
	def ModelDef,
	input map[string]any,
	existing map[string]any,
	p principal.Principal,
	isCreate bool,
) (map[string]any, error) {
	out := make(map[string]any, len(def.Fields))
	for k, v := range existing {
		out[k] = v
	}
	for k, v := range input {
		out[k] = v
	}

	env := buildEvalEnv(out, p)

	// 1. Evaluate defaults on create if missing or empty
	if isCreate {
		for _, f := range def.Fields {
			if f.DefaultExpr == "" {
				continue
			}
			cur, exists := out[f.Name]
			if !exists || isNilOrEmpty(cur) {
				val, err := EvalExpr(f.DefaultExpr, env)
				if err != nil {
					return nil, apperr.Validation(fmt.Sprintf("field %s default_expr failed: %v", f.Name, err))
				}
				out[f.Name] = val
				env[f.Name] = val
			}
		}
	}

	// 2. Coerce types and validate field-level constraints
	clean := make(map[string]any, len(def.Fields))
	for _, f := range def.Fields {
		raw, exists := out[f.Name]
		if !exists || raw == nil || (f.Type != FieldBoolean && fmt.Sprint(raw) == "") {
			if f.Required {
				return nil, apperr.Validation(fmt.Sprintf("%s (%s) is required", f.Label, f.Name))
			}
			continue
		}

		coerced, err := coerceFieldValue(f, raw)
		if err != nil {
			return nil, err
		}
		clean[f.Name] = coerced
	}

	// 3. Evaluate sandboxed cross-field ValidationRules
	valEnv := buildEvalEnv(clean, p)
	for _, rule := range def.Validations {
		if strings.TrimSpace(rule.Expression) == "" {
			continue
		}
		ok, err := EvalBoolExpr(rule.Expression, valEnv)
		if err != nil {
			return nil, apperr.Validation(fmt.Sprintf("validation rule %q error: %v", rule.Name, err))
		}
		if !ok {
			msg := strings.TrimSpace(rule.Message)
			if msg == "" {
				msg = fmt.Sprintf("validation rule %q failed", rule.Name)
			}
			return nil, apperr.Validation(msg)
		}
	}

	return clean, nil
}

func buildEvalEnv(data map[string]any, p principal.Principal) map[string]any {
	env := make(map[string]any, len(data)+2)
	for k, v := range data {
		env[k] = v
	}
	env["principal"] = map[string]any{
		"id":       p.ID,
		"username": p.Username,
		"kind":     string(p.Kind),
		"tenant":   p.EffectiveTenant(),
	}
	return env
}

func isNilOrEmpty(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	return false
}

func coerceFieldValue(f FieldDef, raw any) (any, error) {
	switch f.Type {
	case FieldString, FieldText, FieldRef:
		s := strings.TrimSpace(fmt.Sprint(raw))
		if f.Required && s == "" {
			return nil, apperr.Validation(fmt.Sprintf("%s (%s) is required", f.Label, f.Name))
		}
		if f.Pattern != "" && s != "" {
			matched, err := regexp.MatchString(f.Pattern, s)
			if err != nil {
				return nil, apperr.Validation(fmt.Sprintf("invalid pattern on %s: %v", f.Name, err))
			}
			if !matched {
				return nil, apperr.Validation(fmt.Sprintf("%s format does not match pattern %s", f.Label, f.Pattern))
			}
		}
		return s, nil

	case FieldEnum:
		s := strings.TrimSpace(fmt.Sprint(raw))
		if !slices.Contains(f.EnumValues, s) {
			return nil, apperr.Validation(fmt.Sprintf("%s value %q must be one of %v", f.Label, s, f.EnumValues))
		}
		return s, nil

	case FieldNumber:
		num, ok := toFloat(raw)
		if !ok || math.IsNaN(num) || math.IsInf(num, 0) {
			return nil, apperr.Validation(fmt.Sprintf("%s must be a valid number", f.Label))
		}
		if f.Min != nil && num < *f.Min {
			return nil, apperr.Validation(fmt.Sprintf("%s must be >= %v", f.Label, *f.Min))
		}
		if f.Max != nil && num > *f.Max {
			return nil, apperr.Validation(fmt.Sprintf("%s must be <= %v", f.Label, *f.Max))
		}
		return num, nil

	case FieldBoolean:
		switch v := raw.(type) {
		case bool:
			return v, nil
		case string:
			b, err := strconv.ParseBool(strings.TrimSpace(v))
			if err != nil {
				return nil, apperr.Validation(fmt.Sprintf("%s must be a boolean", f.Label))
			}
			return b, nil
		default:
			return nil, apperr.Validation(fmt.Sprintf("%s must be a boolean", f.Label))
		}

	case FieldDateTime:
		switch v := raw.(type) {
		case time.Time:
			return v.UTC().Format(time.RFC3339), nil
		default:
			s := strings.TrimSpace(fmt.Sprint(raw))
			for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
				if t, err := time.Parse(layout, s); err == nil {
					return t.UTC().Format(time.RFC3339), nil
				}
			}
			return nil, apperr.Validation(fmt.Sprintf("%s must be a valid ISO date or datetime", f.Label))
		}
	}
	return raw, nil
}

// EvalBoolExpr parses and evaluates a sandboxed boolean expression against env.
func EvalBoolExpr(exprStr string, env map[string]any) (bool, error) {
	v, err := EvalExpr(exprStr, env)
	if err != nil {
		return false, err
	}
	return toBool(v), nil
}

// EvalExpr parses and evaluates a sandboxed Go AST expression against env.
func EvalExpr(exprStr string, env map[string]any) (any, error) {
	node, err := parser.ParseExpr(exprStr)
	if err != nil {
		return nil, err
	}
	if err := checkSafeAST(node); err != nil {
		return nil, err
	}
	return evalAST(node, env)
}

func evalAST(n ast.Expr, env map[string]any) (any, error) {
	switch x := n.(type) {
	case *ast.ParenExpr:
		return evalAST(x.X, env)

	case *ast.BasicLit:
		switch x.Kind {
		case token.STRING:
			return strconv.Unquote(x.Value)
		case token.INT:
			i, err := strconv.ParseInt(x.Value, 10, 64)
			if err != nil {
				return nil, err
			}
			return float64(i), nil
		case token.FLOAT:
			return strconv.ParseFloat(x.Value, 64)
		default:
			return nil, fmt.Errorf("unsupported literal %s", x.Value)
		}

	case *ast.Ident:
		switch x.Name {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "nil", "null":
			return nil, nil
		default:
			if v, ok := env[x.Name]; ok {
				return v, nil
			}
			return nil, nil
		}

	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Name == "principal" {
			if m, ok := env["principal"].(map[string]any); ok {
				return m[x.Sel.Name], nil
			}
			return "", nil
		}
		return nil, fmt.Errorf("unsupported selector")

	case *ast.UnaryExpr:
		val, err := evalAST(x.X, env)
		if err != nil {
			return nil, err
		}
		switch x.Op {
		case token.NOT:
			return !toBool(val), nil
		case token.SUB:
			if num, ok := toFloat(val); ok {
				return -num, nil
			}
			return 0.0, nil
		case token.ADD:
			if num, ok := toFloat(val); ok {
				return num, nil
			}
			return 0.0, nil
		}

	case *ast.BinaryExpr:
		// Short-circuit boolean operators
		if x.Op == token.LAND {
			lv, err := evalAST(x.X, env)
			if err != nil {
				return nil, err
			}
			if !toBool(lv) {
				return false, nil
			}
			rv, err := evalAST(x.Y, env)
			if err != nil {
				return nil, err
			}
			return toBool(rv), nil
		}
		if x.Op == token.LOR {
			lv, err := evalAST(x.X, env)
			if err != nil {
				return nil, err
			}
			if toBool(lv) {
				return true, nil
			}
			rv, err := evalAST(x.Y, env)
			if err != nil {
				return nil, err
			}
			return toBool(rv), nil
		}

		lv, err := evalAST(x.X, env)
		if err != nil {
			return nil, err
		}
		rv, err := evalAST(x.Y, env)
		if err != nil {
			return nil, err
		}
		return evalBinary(x.Op, lv, rv)

	case *ast.CallExpr:
		fn := x.Fun.(*ast.Ident).Name
		args := make([]any, 0, len(x.Args))
		for _, a := range x.Args {
			v, err := evalAST(a, env)
			if err != nil {
				return nil, err
			}
			args = append(args, v)
		}
		return evalBuiltin(fn, args)
	}
	return nil, fmt.Errorf("unsupported AST node %T", n)
}

func evalBinary(op token.Token, lv, rv any) (any, error) {
	switch op {
	case token.EQL:
		return valuesEqual(lv, rv), nil
	case token.NEQ:
		return !valuesEqual(lv, rv), nil
	case token.ADD:
		ln, lok := toFloat(lv)
		rn, rok := toFloat(rv)
		if lok && rok {
			return ln + rn, nil
		}
		return fmt.Sprint(lv) + fmt.Sprint(rv), nil
	case token.SUB, token.MUL, token.QUO, token.REM, token.LSS, token.LEQ, token.GTR, token.GEQ:
		ln, lok := toFloat(lv)
		rn, rok := toFloat(rv)
		if !lok || !rok {
			ls, rs := fmt.Sprint(lv), fmt.Sprint(rv)
			switch op {
			case token.LSS:
				return ls < rs, nil
			case token.LEQ:
				return ls <= rs, nil
			case token.GTR:
				return ls > rs, nil
			case token.GEQ:
				return ls >= rs, nil
			}
			return false, nil
		}
		switch op {
		case token.SUB:
			return ln - rn, nil
		case token.MUL:
			return ln * rn, nil
		case token.QUO:
			if rn == 0 {
				return 0.0, nil
			}
			return ln / rn, nil
		case token.REM:
			if int64(rn) == 0 {
				return 0.0, nil
			}
			return float64(int64(ln) % int64(rn)), nil
		case token.LSS:
			return ln < rn, nil
		case token.LEQ:
			return ln <= rn, nil
		case token.GTR:
			return ln > rn, nil
		case token.GEQ:
			return ln >= rn, nil
		}
	}
	return nil, nil
}

func evalBuiltin(name string, args []any) (any, error) {
	now := time.Now().UTC()
	switch name {
	case "now":
		return now.Format(time.RFC3339), nil
	case "today":
		return now.Format("2006-01-02"), nil
	case "uuid":
		return uuid.NewString(), nil
	case "seq":
		prefix := "REC"
		if len(args) > 0 && fmt.Sprint(args[0]) != "" {
			prefix = strings.ToUpper(fmt.Sprint(args[0]))
		}
		n := atomic.AddUint64(&seqCounter, 1)
		return fmt.Sprintf("%s-%s-%04d", prefix, now.Format("060102"), n%10000), nil
	case "len":
		if len(args) == 0 || args[0] == nil {
			return 0.0, nil
		}
		return float64(len([]rune(fmt.Sprint(args[0])))), nil
	case "contains":
		if len(args) < 2 {
			return false, nil
		}
		return strings.Contains(fmt.Sprint(args[0]), fmt.Sprint(args[1])), nil
	case "matches":
		if len(args) < 2 {
			return false, nil
		}
		ok, err := regexp.MatchString(fmt.Sprint(args[1]), fmt.Sprint(args[0]))
		return ok, err
	case "isEmpty":
		if len(args) == 0 {
			return true, nil
		}
		return isNilOrEmpty(args[0]), nil
	case "in":
		if len(args) < 2 {
			return false, nil
		}
		target := args[0]
		for _, candidate := range args[1:] {
			if valuesEqual(target, candidate) {
				return true, nil
			}
		}
		return false, nil
	}
	return nil, fmt.Errorf("unknown builtin %s", name)
}

func valuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if an, aok := toFloat(a); aok {
		if bn, bok := toFloat(b); bok {
			return an == bn
		}
	}
	if ab, ok := a.(bool); ok {
		if bb, ok := b.(bool); ok {
			return ab == bb
		}
	}
	return fmt.Sprint(a) == fmt.Sprint(b)
}

func toBool(v any) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case int:
		return x != 0
	case string:
		return x != "" && x != "false" && x != "0"
	default:
		return true
	}
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
