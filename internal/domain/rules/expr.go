// Package rules исполняет ограниченный набор числовых выражений из YAML.
package rules

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"strconv"
)

// Синтаксическое дерево не исполняется. При загрузке выбираем только
// разрешённые операции. Сравнения возвращают 0 или 1.
type expr func(map[string]float64) (float64, error)
type operator func(float64, float64) float64

func bit(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

var binary = map[token.Token]operator{
	token.ADD:  func(a, b float64) float64 { return a + b },
	token.SUB:  func(a, b float64) float64 { return a - b },
	token.MUL:  func(a, b float64) float64 { return a * b },
	token.QUO:  func(a, b float64) float64 { return a / b },
	token.LSS:  func(a, b float64) float64 { return bit(a < b) },
	token.GTR:  func(a, b float64) float64 { return bit(a > b) },
	token.LEQ:  func(a, b float64) float64 { return bit(a <= b) },
	token.GEQ:  func(a, b float64) float64 { return bit(a >= b) },
	token.EQL:  func(a, b float64) float64 { return bit(a == b) },
	token.NEQ:  func(a, b float64) float64 { return bit(a != b) },
	token.LAND: func(a, b float64) float64 { return bit(a != 0 && b != 0) },
	token.LOR:  func(a, b float64) float64 { return bit(a != 0 || b != 0) },
}
var unary = map[string]func(float64) float64{
	"floor": math.Floor, "ceil": math.Ceil, "round": math.Round, "abs": math.Abs, "sqrt": math.Sqrt,
	"-": func(a float64) float64 { return -a }, "!": func(a float64) float64 { return bit(a == 0) },
}

func finite(v float64) (float64, error) {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("результат вне диапазона")
	}
	return v, nil
}

type symbols map[string]bool

func (s symbols) compile(raw string) (expr, error) {
	if len(raw) == 0 || len(raw) > 1024 {
		return nil, fmt.Errorf("длина формулы должна быть от 1 до 1024 байт")
	}
	node, err := parser.ParseExpr(raw)
	if err != nil {
		return nil, fmt.Errorf("синтаксис формулы: %w", err)
	}
	return s.node(node, 0)
}

func (s symbols) node(n ast.Expr, depth int) (expr, error) {
	if depth > 40 {
		return nil, fmt.Errorf("слишком много вложенных выражений")
	}
	switch v := n.(type) {
	case *ast.ParenExpr:
		return s.node(v.X, depth+1)
	case *ast.Ident:
		s[v.Name] = true
		return func(m map[string]float64) (float64, error) {
			a, ok := m[v.Name]
			if !ok {
				return 0, fmt.Errorf("нет значения %s", v.Name)
			}
			return finite(a)
		}, nil
	case *ast.BasicLit:
		a, err := strconv.ParseFloat(v.Value, 64)
		if err != nil {
			return nil, fmt.Errorf("ожидалось число")
		}
		return func(map[string]float64) (float64, error) { return a, nil }, nil
	case *ast.BinaryExpr:
		return s.pair(v.X, v.Y, depth+1, binary[v.Op], v.Op)
	case *ast.UnaryExpr:
		return s.single(v.X, depth+1, unary[v.Op.String()])
	case *ast.CallExpr:
		return s.call(v, depth+1)
	}
	return nil, fmt.Errorf("неподдерживаемая операция")
}

func (s symbols) call(v *ast.CallExpr, depth int) (expr, error) {
	f, ok := v.Fun.(*ast.Ident)
	if !ok || v.Ellipsis.IsValid() {
		return nil, fmt.Errorf("запрещённый вызов")
	}
	switch len(v.Args) {
	case 1:
		return s.single(v.Args[0], depth, unary[f.Name])
	case 2:
		op := map[string]operator{"min": math.Min, "max": math.Max, "pow": math.Pow}[f.Name]
		return s.pair(v.Args[0], v.Args[1], depth, op, token.ILLEGAL)
	}
	return nil, fmt.Errorf("неверное число аргументов %s", f.Name)
}
func (s symbols) single(x ast.Expr, depth int, op func(float64) float64) (expr, error) {
	if op == nil {
		return nil, fmt.Errorf("неизвестная унарная операция")
	}
	arg, err := s.node(x, depth)
	if err != nil {
		return nil, err
	}
	return func(m map[string]float64) (float64, error) {
		a, err := arg(m)
		if err != nil {
			return 0, err
		}
		return finite(op(a))
	}, nil
}
func (s symbols) pair(x, y ast.Expr, depth int, op operator, t token.Token) (expr, error) {
	if op == nil {
		return nil, fmt.Errorf("неизвестная бинарная операция")
	}
	left, err := s.node(x, depth)
	if err != nil {
		return nil, err
	}
	right, err := s.node(y, depth)
	if err != nil {
		return nil, err
	}
	return func(m map[string]float64) (float64, error) {
		a, err := left(m)
		if err != nil {
			return 0, err
		}
		if t == token.LAND && a == 0 {
			return 0, nil
		}
		if t == token.LOR && a != 0 {
			return 1, nil
		}
		b, err := right(m)
		if err != nil {
			return 0, err
		}
		if t == token.QUO && b == 0 {
			return 0, fmt.Errorf("деление на ноль")
		}
		return finite(op(a, b))
	}, nil
}
