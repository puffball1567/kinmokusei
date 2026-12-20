package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

const privateTaskShiftAPI = `
type digits int8
type unsigned uint8
type wide uint64
type Counter struct{ Seed int }

func Value(n digits) int { return int(n) }
func Unsigned(n unsigned) int { return int(n) }
func Wide(n wide) uint64 { return uint64(n) }
func Pair(n digits, next int) int { return int(n)*100+next }
func ValueWithAny(n digits, next any) int { return int(n)*100+next.(int) }
func Send(out chan<- int, n digits) { out <- int(n) }
func Join(first digits, rest ...digits) int {
 sum:=int(first)
 for _,n:=range rest { sum+=int(n) }
 return sum
}
func Tail() []digits { return []digits{2,3} }
func Factory(seed int) func(digits) int { return func(n digits)int{return seed+int(n)} }
func ObservedFactory(seed int,visit func(int)) func(digits) int { visit(2);return Factory(seed) }
func (c Counter) Add(n digits) int { return c.Seed+int(n) }
func Step[T ~int8](n T) T { return n+1 }
func WithCallback(n digits, fn func(digits)digits) int { return int(fn(n)) }
func CallbackFirst(fn func(digits)digits,n digits) int { return int(fn(n)) }
func Hidden(n digits) digits { return n }
func Now(log []int,n digits,tail int,mode int) int {
 log[2]=int(n)
 if mode==1{panic(int(n))}
 log[3]=tail
 return int(n)+tail
}
`

func preparePrivateTaskShiftModule(t *testing.T, root string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module private-task-shift.test\n\ngo 1.23\n\nrequire example.com/task-shift-ops v0.0.0\nreplace example.com/task-shift-ops => ./ops\n",
		"ops/go.mod": "module example.com/task-shift-ops\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + privateTaskShiftAPI,
	}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123PrivateTaskShiftTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/shifts.go",
		topic:     "contextual shifts in Task arguments with private Go parameter types",
		goSetup:   privateTaskShiftAPI + "\nvar bits int\nvar frac float64\n",
		kmSetup:   "import go ops from \"example.com/task-shift-ops\";\nlet bits=0;\nlet frac:float64=0;",
		prepareKM: preparePrivateTaskShiftModule,
		cases: []upstreamGoTypeCase{
			{"signed private parameter, public result", `go Value(1<<bits)`, `_=await go ops.Value(1<<bits);`, "", ""},
			{"integral floating literal", `go Value(1.0<<bits)`, `_=await go ops.Value(1.0<<bits);`, "", ""},
			{"largest fitting left operand", `go Value(127<<bits)`, `_=await go ops.Value(127<<bits);`, "", ""},
			{"most negative fitting left operand", `go Value(-128<<bits)`, `_=await go ops.Value(-128<<bits);`, "", ""},
			{"wide unsigned left operand", `go Wide((1<<63)<<bits)`, `_=await go ops.Wide((1<<63)<<bits);`, "", ""},
			{"bitwise operation on deferred shifts", `go Value((1<<bits)|(2<<bits))`, `_=await go ops.Value((1<<bits)|(2<<bits));`, "", ""},
			{"void task", `go Send(make(chan int),1<<bits)`, `await go ops.Send(goChannel<int>(0),1<<bits);`, "", ""},
			{"method value", `c:=Counter{Seed:2};f:=c.Add;go f(1<<bits)`, `const c=ops.Counter{Seed:2};const f=c.Add;_=await go f(1<<bits);`, "", ""},
			{"returned callable", `go Factory(7)(1.0<<bits)`, `_=await go ops.Factory(7)(1.0<<bits);`, "", ""},
			{"nonempty variadic tail", `go Join(1<<bits,2<<bits,3)`, `_=await go ops.Join(1<<bits,2<<bits,3);`, "", ""},
			{"omitted variadic tail", `go Join(1<<bits)`, `_=await go ops.Join(1<<bits);`, "", ""},
			{"spread tail with a contextual fixed argument", `go Join(1<<bits,Tail()...)`, `_=await go ops.Join(1<<bits,ops.Tail()...);`, "", ""},
			{"callback after an earlier shift", `go WithCallback(1<<bits,Step)`, `_=await go ops.WithCallback(1<<bits,ops.Step);`, "", ""},
			{"callback before a later shift", `go CallbackFirst(Step,1<<bits)`, `_=await go ops.CallbackFirst(ops.Step,1<<bits);`, "", ""},
			{"interface parameter alongside a private parameter", `go ValueWithAny(1<<bits,7)`, `_=await go ops.ValueWithAny(1<<bits,7);`, "", ""},
			{"private result and private parameter", `go Hidden(1<<bits)`, `_=await go ops.Hidden(1<<bits);`, "", ""},
			{"signed left operand overflow", `go Value(128<<bits) // want-error`, `_=await go ops.Value(128<<bits); // want-error`, "overflows", "overflows"},
			{"unsigned left operand overflow", `go Unsigned(256<<bits) // want-error`, `_=await go ops.Unsigned(256<<bits); // want-error`, "overflows", "overflows"},
			{"negative left operand for unsigned parameter", `go Unsigned(-1<<bits) // want-error`, `_=await go ops.Unsigned(-1<<bits); // want-error`, "overflows", "overflows"},
			{"typed float left operand", `go Value(float64(1)<<bits) // want-error`, `_=await go ops.Value(float64(1)<<bits); // want-error`, "must be integer", "requires integer operands"},
			{"float right operand", `go Value(1<<frac) // want-error`, `_=await go ops.Value(1<<frac); // want-error`, "must be integer", "requires integer operands"},
			{"stored shift retains int", `n:=1<<bits;go Value(n) // want-error`, `const n=1<<bits;_=await go ops.Value(n); // want-error`, "cannot use", "cannot use"},
		},
	}})
}
