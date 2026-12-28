package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const privateTaskInterfaceAPI = `
type digit int8
type item int
type view interface{ Value() int }

func (v *item) Value() int {
	if v == nil {
		return 7
	}
	return int(*v)
}
func Seed(n int) digit { return digit(n) }
func Number(v digit) int { return int(v) }
func Item(n int) *item { v := item(n); return &v }
func Missing() *item { return nil }
func Views(n int) []view { return []view{Item(n), Missing(), nil} }
func Items(n int) []*item { return []*item{Item(n)} }
func Read[T ~int8](x T, v view) T {
	if v == nil {
		return x - 1
	}
	return x + T(v.Value())
}
func Both[A, B ~int8](x A, y B, v view) B { return B(x) + Read(y, v) }
func Fixed[A ~int, B ~int8](x A, y B, v view) B { return B(x) + Read(y, v) }
func Twice[T ~int8](x T) T { return x*2 }
func Apply[T ~int8](x T, f func(T) T, v view) T { return Read(f(x), v) }
func ApplyFirst[T ~int8](f func(T) T, x T, v view) T { return Read(f(x), v) }
func Many[T ~int8](x T, vs ...view) T {
	for _, v := range vs {
		x = Read(x, v)
	}
	return x
}
func WithTail[T ~int8](x T, head view, tail ...view) T {
	return Many(Read(x, head), tail...)
}
func Packed(vs ...view) []view { return vs }
func EmptyViews() []view { return []view{} }
func Inspect(vs ...view) int {
	if vs == nil {
		return -1
	}
	result := len(vs)*100 + cap(vs)*10
	for _, v := range vs {
		result *= 3
		if v == nil {
			result--
		} else {
			result += v.Value()
		}
	}
	return result
}
func InspectHead[T ~int8](x T, head view, tail ...view) int {
	return int(Read(x, head)) + Inspect(tail...)
}
func InspectPublic[T ~int](x T, vs ...view) T { return x + T(Inspect(vs...)) }
func InspectFixed[A ~int, B ~int8](x A, y B, vs ...view) int {
	return int(x) + int(y) + Inspect(vs...)
}
func InspectCallback[T ~int8](f func(T) T, x T, vs ...view) int {
	return int(f(x)) + Inspect(vs...)
}
func InspectInto(out chan<- int, vs ...view) { out <- Inspect(vs...) }
func Inspector(visit func(int) int) func(...view) int {
	visit(1)
	return Inspect
}
func InspectPair[T ~int8](x T, vs ...view) (T, int) { return x, Inspect(vs...) }
func NilInspector() func(...view) int { return nil }
func WithReader(f func(digit) digit, vs ...view) int { return int(f(3)) + Inspect(vs...) }
func Raise(n int) { panic(n) }
func RecoverViews(note func(int) int, vs ...view) {
	recovered := recover()
	note(1000 + Inspect(vs...))
	switch value := recovered.(type) {
	case nil:
		note(70)
	case int:
		note(2000 + value)
	default:
		note(79)
	}
}
func RecoveryFactory(note func(int) int) func(func(int) int, ...view) {
	note(1)
	return RecoverViews
}
func DeferredGeneric[T ~int8](note func(int) int, x T, head view, f func(T)T, vs ...view) (T, int) {
	n := Inspect(vs...)
	note(1000 + int(Read(f(x), head)) + n)
	return x, n
}
func Send[T ~int8](x T, v view, dst chan<- int) { dst <- int(Read(x, v)) }
func Trace[T ~int8](x T, offset T, v view, last int) T {
	return Read(x+offset, v) + T(last)
}
`

func preparePrivateTaskInterfaceModule(t *testing.T, root string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(root, "ops"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":     "module private-task-interfaces.test\n\ngo 1.23\n\nrequire example.com/task-interface-ops v0.0.0\nreplace example.com/task-interface-ops => ./ops\n",
		"ops/go.mod": "module example.com/task-interface-ops\n\ngo 1.23\n",
		"ops/api.go": "package ops\n" + privateTaskInterfaceAPI,
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpstreamGo123PrivateTaskInterfaceTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/expr3.go",
		topic:     "generic Task assignment to private interface parameters",
		goSetup:   privateTaskInterfaceAPI + "\nvar bits int\n",
		kmSetup:   "import go ops from \"example.com/task-interface-ops\";\nlet bits=0;",
		prepareKM: preparePrivateTaskInterfaceModule,
		cases: []upstreamGoTypeCase{
			{"concrete pointer", `go Read(Seed(2), Item(3))`, `_=await go ops.Read(ops.Seed(2),ops.Item(3));`, "", ""},
			{"typed nil in interface", `go Read(Seed(2), Missing())`, `_=await go ops.Read(ops.Seed(2),ops.Missing());`, "", ""},
			{"nil interface", `go Read(Seed(2), nil)`, `_=await go ops.Read(ops.Seed(2),nil);`, "", ""},
			{"two inference arguments", `go Both(Seed(2), Seed(3), Item(4))`, `_=await go ops.Both(ops.Seed(2),ops.Seed(3),ops.Item(4));`, "", ""},
			{"partially explicit instantiation", `go Fixed[int](2, Seed(3), Item(4))`, `_=await go ops.Fixed<int>(2,ops.Seed(3),ops.Item(4));`, "", ""},
			{"contextual generic callback", `go Apply(Seed(2), Twice, Item(3))`, `_=await go ops.Apply(ops.Seed(2),ops.Twice,ops.Item(3));`, "", ""},
			{"callback and witness in the prefix", `go ApplyFirst(Twice, Seed(2), Item(3))`, `_=await go ops.ApplyFirst(ops.Twice,ops.Seed(2),ops.Item(3));`, "", ""},
			{"mixed variadic arguments", `go Many(Seed(2), Item(3), Missing(), nil)`, `_=await go ops.Many(ops.Seed(2),ops.Item(3),ops.Missing(),nil);`, "", ""},
			{"spread private interface slice", `go Many(Seed(2), Views(3)...)`, `_=await go ops.Many(ops.Seed(2),ops.Views(3)...);`, "", ""},
			{"spread after a private interface assignment", `go WithTail(Seed(2), Item(3), Views(4)...)`, `_=await go ops.WithTail(ops.Seed(2),ops.Item(3),ops.Views(4)...);`, "", ""},
			{"spread literal with inferred private result", `go Many(Seed(2), []view{Item(3), Missing(), nil}...)`, `_=await go ops.Many(ops.Seed(2),[ops.Item(3),ops.Missing(),nil]...);`, "", ""},
			{"empty spread literal with inferred private result", `go Many(Seed(2), []view{}...)`, `_=await go ops.Many(ops.Seed(2),[]...);`, "", ""},
			{"spread literal after a private interface assignment", `go InspectHead(Seed(2), Item(3), []view{Item(4)}...)`, `_=await go ops.InspectHead(ops.Seed(2),ops.Item(3),[ops.Item(4)]...);`, "", ""},
			{"literal in a partially explicit call", `go InspectFixed[int](2, Seed(3), []view{Item(4)}...)`, `_=await go ops.InspectFixed<int>(2,ops.Seed(3),[ops.Item(4)]...);`, "", ""},
			{"literal in a fully explicit call", `go InspectPublic[int](2, []view{Item(3)}...)`, `_=await go ops.InspectPublic<int>(2,[ops.Item(3)]...);`, "", ""},
			{"literal with inferred public specialization", `go InspectPublic(2, []view{Item(3)}...)`, `_=await go ops.InspectPublic(2,[ops.Item(3)]...);`, "", ""},
			{"generic callback before a spread literal", `go InspectCallback(Twice, Seed(2), []view{Item(3)}...)`, `_=await go ops.InspectCallback(ops.Twice,ops.Seed(2),[ops.Item(3)]...);`, "", ""},
			{"literal in a nongeneric void call", `go InspectInto(make(chan int, 1), []view{Item(3)}...)`, `await go ops.InspectInto(goChannel<int>(1),[ops.Item(3)]...);`, "", ""},
			{"empty literal with no fixed parameters", `go Inspect([]view{}...)`, `_=await go ops.Inspect([]...);`, "", ""},
			{"literal has an invalid element", `go Many(Seed(2), []view{Item(3), false}...) // want-error`, `_=await go ops.Many(ops.Seed(2),[ops.Item(3),false]...); // want-error`, "cannot use", "cannot use"},
			{"literal pointer receiver mismatch", `go Inspect([]view{item(3)}...) // want-error`, `_=await go ops.Inspect([*ops.Item(3)]...); // want-error`, "pointer receiver", "cannot use"},
			{"omitted variadic tail", `go Many(Seed(2))`, `_=await go ops.Many(ops.Seed(2));`, "", ""},
			{"void call with directional channel", `go Send(Seed(2), Item(3), make(chan int, 1))`, `await go ops.Send(ops.Seed(2),ops.Item(3),goChannel<int>(1));`, "", ""},
			{"private shift width after typed argument", `go Trace(Seed(2), 127<<bits, Item(3), 0)`, `_=await go ops.Trace(ops.Seed(2),127<<bits,ops.Item(3),0);`, "", ""},
			{"missing interface method", `go Read(Seed(2), 3) // want-error`, `_=await go ops.Read(ops.Seed(2),3); // want-error`, "missing method Value", "missing method Value"},
			{"pointer receiver is not a value method", `go Read(Seed(2), item(3)) // want-error`, `_=await go ops.Read(ops.Seed(2),*ops.Item(3)); // want-error`, "method Value has pointer receiver", "method Value has pointer receiver"},
			{"invalid variadic argument", `go Many(Seed(2), Item(3), 4) // want-error`, `_=await go ops.Many(ops.Seed(2),ops.Item(3),4); // want-error`, "missing method Value", "missing method Value"},
			{"spread concrete pointer slice", `go Many(Seed(2), Items(3)...) // want-error`, `_=await go ops.Many(ops.Seed(2),ops.Items(3)...); // want-error`, "cannot use", "cannot use"},
			{"shift operand overflow", `go Trace(Seed(2), 128<<bits, Item(3), 0) // want-error`, `_=await go ops.Trace(ops.Seed(2),128<<bits,ops.Item(3),0); // want-error`, "overflows", "overflows"},
		},
	}})
}

func TestUpstreamGo123PrivateVariadicLiteralCalls(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/expr3.go",
		topic:     "Go calls with a private interface variadic literal",
		goSetup:   privateTaskInterfaceAPI + "\nfunc identity[T any](v T) T { return v }",
		kmSetup:   "import go ops from \"example.com/task-interface-ops\";\nclass Keeper { public function keep<T>(v:T):T{return v;} }",
		prepareKM: preparePrivateTaskInterfaceModule,
		cases: []upstreamGoTypeCase{
			{"concrete and nil elements", `_=Inspect([]view{Item(3),Missing(),nil}...)`, `_=ops.Inspect([ops.Item(3),ops.Missing(),nil]...);`, "", ""},
			{"empty literal", `_=Inspect([]view{}...)`, `_=ops.Inspect([]...);`, "", ""},
			{"omitted tail", `_=Inspect()`, `_=ops.Inspect();`, "", ""},
			{"existing slice", `_=Inspect(Views(3)...)`, `_=ops.Inspect(ops.Views(3)...);`, "", ""},
			{"private generic type argument", `_=Number(Many(Seed(2),[]view{Item(3)}...))`, `_=ops.Number(ops.Many(ops.Seed(2),[ops.Item(3)]...));`, "", ""},
			{"fixed argument assigned to the private interface", `_=InspectHead(Seed(2),Item(3),[]view{nil}...)`, `_=ops.InspectHead(ops.Seed(2),ops.Item(3),[nil]...);`, "", ""},
			{"partial specialization", `_=InspectFixed[int](2,Seed(3),[]view{}...)`, `_=ops.InspectFixed<int>(2,ops.Seed(3),[]...);`, "", ""},
			{"inferred public specialization", `_=InspectPublic(2,[]view{Item(3)}...)`, `_=ops.InspectPublic(2,[ops.Item(3)]...);`, "", ""},
			{"generic callback before literal", `_=InspectCallback(Twice,Seed(2),[]view{}...)`, `_=ops.InspectCallback(ops.Twice,ops.Seed(2),[]...);`, "", ""},
			{"bound source generic method before literal", `_=WithReader(identity,[]view{nil}...)`, `const k=new Keeper();_=ops.WithReader(k.keep,[nil]...);`, "", ""},
			{"private and public tuple results", `x,n:=InspectPair(Seed(2),[]view{Item(3)}...);_,_=Number(x),n`, `const [x,n]=ops.InspectPair(ops.Seed(2),[ops.Item(3)]...);_=ops.Number(x);_=n;`, "", ""},
			{"ordinary void call", `InspectInto(make(chan int,1),[]view{Item(3)}...)`, `ops.InspectInto(goChannel<int>(1),[ops.Item(3)]...);`, "", ""},
			{"goroutine with an empty spread", `go InspectInto(make(chan int,1),[]view{}...)`, `go ops.InspectInto(goChannel<int>(1),[]...);`, "", ""},
			{"literal rejects a nonimplementing value", `_=Inspect([]view{true}...) // want-error`, `_=ops.Inspect([true]...); // want-error`, "cannot use", "cannot use"},
			{"stored slice is invariant", `_=Inspect(Items(3)...) // want-error`, `_=ops.Inspect(ops.Items(3)...); // want-error`, "cannot use", "cannot use"},
			{"invalid fixed argument alongside literal", `_=InspectHead(Seed(2),2,[]view{}...) // want-error`, `_=ops.InspectHead(ops.Seed(2),2,[]...); // want-error`, "missing method Value", "missing method Value"},
		},
	}})
}

func TestUpstreamGo123PrivateVariadicLiteralDefers(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream:  "check/stmt0.go",
		topic:     "Go defer with a private interface variadic literal",
		goSetup:   privateTaskInterfaceAPI + "\nfunc note(v int) int { return v }; func id[T any](v T) T {return v}",
		kmSetup:   "import go ops from \"example.com/task-interface-ops\";\nfunction note(v:int):int{return v;}\nclass Keeper{public function keep<T>(v:T):T{return v;}}",
		prepareKM: preparePrivateTaskInterfaceModule,
		cases: []upstreamGoTypeCase{
			{"mixed concrete and nil literal", `defer Inspect([]view{Item(3),Missing(),nil}...)`, `defer ops.Inspect([ops.Item(3),ops.Missing(),nil]...);`, "", ""},
			{"empty literal", `defer Inspect([]view{}...)`, `defer ops.Inspect([]...);`, "", ""},
			{"dynamic callee", `defer RecoveryFactory(note)(note,[]view{Item(3)}...)`, `defer ops.RecoveryFactory(note)(note,[ops.Item(3)]...);`, "", ""},
			{"inside exception frame", `defer RecoverViews(note,[]view{}...)`, `try{defer ops.RecoverViews(note,[]...);}finally{}`, "", ""},
			{"generic discards tuple results", `defer DeferredGeneric(note,Seed(2),Item(3),Twice,[]view{Item(4)}...)`, `defer ops.DeferredGeneric(note,ops.Seed(2),ops.Item(3),ops.Twice,[ops.Item(4)]...);`, "", ""},
			{"partially explicit generic", `defer InspectFixed[int](2,Seed(3),[]view{}...)`, `defer ops.InspectFixed<int>(2,ops.Seed(3),[]...);`, "", ""},
			{"inferred public type argument", `defer InspectPublic(2,[]view{Item(3)}...)`, `defer ops.InspectPublic(2,[ops.Item(3)]...);`, "", ""},
			{"generic callback in bound prefix", `defer InspectCallback(Twice,Seed(2),[]view{}...)`, `defer ops.InspectCallback(ops.Twice,ops.Seed(2),[]...);`, "", ""},
			{"native method callback", `defer WithReader(id,[]view{nil}...)`, `const k=new Keeper();defer ops.WithReader(k.keep,[nil]...);`, "", ""},
			{"existing slice", `defer Inspect(Views(3)...)`, `defer ops.Inspect(ops.Views(3)...);`, "", ""},
			{"invalid interface element", `defer Inspect([]view{true}...) // want-error`, `defer ops.Inspect([true]...); // want-error`, "cannot use", "cannot use"},
			{"invariant stored slice", `defer Inspect(Items(3)...) // want-error`, `defer ops.Inspect(ops.Items(3)...); // want-error`, "cannot use", "cannot use"},
			{"invalid fixed argument", `defer InspectHead(Seed(2),2,[]view{}...) // want-error`, `defer ops.InspectHead(ops.Seed(2),2,[]...); // want-error`, "missing method Value", "missing method Value"},
		},
	}})
}

func TestPrivateTaskInterfaceInputsMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	preparePrivateTaskInterfaceModule(t, root)
	const source = `import go ops from "example.com/task-interface-ops";
class Keeper {public function keep<T>(v:T):T{return v;}}
export function Run(n:int):int[] {
  const x=ops.Seed(n);
  const y=ops.Seed(n+2);
  const dst=goChannel<int>(2);
  await go ops.Send(x,ops.Item(n),dst);
  await go ops.InspectInto(dst,[ops.Item(n),ops.Missing()]...);
  return [
    ops.Number(await go ops.Read(x,ops.Item(n))),
    ops.Number(await go ops.Read(x,ops.Missing())),
    ops.Number(await go ops.Read(x,nil)),
    ops.Number(await go ops.Both(x,y,ops.Item(n))),
    ops.Number(await go ops.Fixed<int>(n,y,ops.Item(n))),
    ops.Number(await go ops.Apply(x,ops.Twice,ops.Item(n))),
    ops.Number(await go ops.ApplyFirst(ops.Twice,x,ops.Item(n))),
    ops.Number(await go ops.Many(x,ops.Item(n),ops.Missing(),nil)),
    ops.Number(await go ops.Many(x,ops.Views(n)...)),
    ops.Number(await go ops.WithTail(x,ops.Item(n+1),ops.Views(n)...)),
    ops.Number(await go ops.Many(x,[ops.Item(n),ops.Missing(),nil]...)),
    ops.Number(await go ops.Many(x,[]...)),
    await go ops.InspectHead(x,ops.Item(n),[ops.Item(n+1),nil]...),
    await go ops.InspectHead(x,ops.Missing(),[]...),
    await go ops.InspectPublic(n,[ops.Item(n)]...),
    await go ops.InspectCallback(ops.Twice,x,[ops.Item(n)]...),
    await go ops.Inspect([ops.Item(n),nil,ops.Missing()]...),
    await go ops.Inspect([]...),
    await go ops.Inspect(),
    await go ops.Inspect(ops.Packed()...),
    await go ops.Inspect(ops.Views(n)[:0:0]...),
    <-dst,
    <-dst,
  ];
}
export function Order(bits:int,visit:(step:int)=>int):int {
  return ops.Number(await go ops.Trace(ops.Seed(visit(1)),127<<bits,ops.Item(visit(2)),visit(3)));
}
export function LiteralOrder(mode:int,visit:(step:int)=>int):int {
  if (mode===0) {
    return await go ops.Inspector(visit)([ops.Item(visit(2)),ops.Missing(),ops.Item(visit(3))]...);
  }
  return await go ops.InspectHead(ops.Seed(visit(1)),ops.Item(visit(2)),[ops.Item(visit(3)),ops.Item(visit(4))]...);
}
export function Direct(n:int):int[] {
  const k=new Keeper();
  const x=ops.Seed(n);
  const [first,second]=ops.InspectPair(x,[ops.Item(n),nil]...);
  const dst=goChannel<int>(1);
  ops.InspectInto(dst,[ops.Item(n),ops.Missing()]...);
  return [ops.Number(first),second,<-dst,
    ops.Inspect([ops.Item(n),ops.Missing(),nil]...),
    ops.Inspect([]...),
    ops.Inspect(),
    ops.Inspect(ops.Packed()...),
    ops.Inspect(ops.Views(n)...),
    ops.Number(ops.Many(x,[ops.Item(n),nil]...)),
    ops.InspectHead(x,ops.Item(n+1),[]...),
    ops.InspectFixed<int>(n,x,[ops.Item(n)]...),
    ops.InspectPublic(n,[ops.Item(n)]...),
    ops.InspectCallback(ops.Twice,x,[]...),
    ops.WithReader(k.keep,[ops.Item(n)]...)
  ];
}
export function DirectOrder(mode:int,visit:(step:int)=>int):int {
  if (mode===0) {
    return ops.Inspector(visit)([ops.Item(visit(2)),ops.Missing(),ops.Item(visit(3))]...);
  }
  if (mode===1) {
    return ops.NilInspector()([ops.Item(visit(1)),ops.Item(visit(2))]...);
  }
  if (mode===2) {
    return ops.Inspector(visit)([]...);
  }
  const dst=goChannel<int>(1);
  go ops.InspectInto(dst,[ops.Item(visit(1)),ops.Item(visit(2))]...);
  const snapshot=visit(3);
  return snapshot + <-dst;
}
export function DeferredOrder(mode:int,visit:(step:int)=>int):int {
  defer visit(90);
  if (mode===0) {
    defer ops.RecoverViews(visit);
    defer ops.RecoverViews(visit,[]...);
    defer ops.RecoverViews(visit,[ops.Item(visit(2)),ops.Missing(),nil]...);
    visit(3);
    return 4;
  }
  if (mode===1) {
    defer ops.RecoveryFactory(visit)(visit,[ops.Item(visit(2))]...);
    visit(3);
    ops.Raise(41);
  }
  defer ops.RecoverViews(visit,[]...);
  defer ops.NilInspector()([]...);
  visit(4);
  return 6;
}
export function FramedDefer(mode:int,visit:(step:int)=>int):int {
  defer visit(90);
  try {
    defer ops.RecoverViews(visit,[]...);
    defer visit(85);
  } finally {visit(80);}
  defer ops.DeferredGeneric(visit,ops.Seed(visit(1)),ops.Item(visit(2)),ops.Twice,[ops.Item(visit(3)),nil]...);
  visit(4);
  if (mode===1) {ops.Raise(42);}
  return 8;
}
`
	entry := filepath.Join(root, "entry.km")
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, ds, err := EmitGoWithSourceMap([]string{entry}, "taskinputs")
	if err != nil || len(ds) != 0 {
		t.Fatalf("emit: %v %v", err, ds)
	}
	plain, ds, err := EmitGo([]string{entry}, "taskinputs")
	if err != nil || len(ds) != 0 || !bytes.Equal(plain, generated.GoSource) {
		t.Fatalf("ordinary emit: %v %v", err, ds)
	}
	if bytes.Contains(generated.GoSource, []byte("ops.view")) || bytes.Contains(generated.GoSource, []byte("ops.digit")) {
		t.Fatalf("private type leaked into generated Go:\n%s", generated.GoSource)
	}
	const reference = `package reference

import ops "example.com/task-interface-ops"

func identity[T any](v T) T { return v }

func Run(n int) []int {
	x, y := ops.Seed(n), ops.Seed(n+2)
	dst := make(chan int, 2)
	done := make(chan struct{})
	go func() { ops.Send(x, ops.Item(n), dst); close(done) }()
	<-done
	go ops.InspectInto(dst, ops.Packed(ops.Item(n), ops.Missing())...)
	empty := ops.EmptyViews()
	return []int{
		ops.Number(ops.Read(x, ops.Item(n))),
		ops.Number(ops.Read(x, ops.Missing())),
		ops.Number(ops.Read(x, nil)),
		ops.Number(ops.Both(x, y, ops.Item(n))),
		ops.Number(ops.Fixed[int](n, y, ops.Item(n))),
		ops.Number(ops.Apply(x, ops.Twice, ops.Item(n))),
		ops.Number(ops.ApplyFirst(ops.Twice, x, ops.Item(n))),
		ops.Number(ops.Many(x, ops.Item(n), ops.Missing(), nil)),
		ops.Number(ops.Many(x, ops.Views(n)...)),
		ops.Number(ops.WithTail(x, ops.Item(n+1), ops.Views(n)...)),
		ops.Number(ops.Many(x, ops.Packed(ops.Item(n), ops.Missing(), nil)...)),
		ops.Number(ops.Many(x, empty...)),
		ops.InspectHead(x, ops.Item(n), ops.Packed(ops.Item(n+1), nil)...),
		ops.InspectHead(x, ops.Missing(), empty...),
		ops.InspectPublic(n, ops.Packed(ops.Item(n))...),
		ops.InspectCallback(ops.Twice, x, ops.Packed(ops.Item(n))...),
		ops.Inspect(ops.Packed(ops.Item(n), nil, ops.Missing())...),
		ops.Inspect(empty...),
		ops.Inspect(),
		ops.Inspect(ops.Packed()...),
		ops.Inspect(ops.Views(n)[:0:0]...),
		<-dst,
		<-dst,
	}
}
func Order(bits int, visit func(int) int) int {
	x := ops.Seed(visit(1))
	offset := x
	offset = 127 << bits
	return ops.Number(ops.Trace(x, offset, ops.Item(visit(2)), visit(3)))
}
func LiteralOrder(mode int, visit func(int) int) int {
	if mode == 0 {
		return ops.Inspector(visit)(ops.Packed(ops.Item(visit(2)), ops.Missing(), ops.Item(visit(3)))...)
	}
	return ops.InspectHead(ops.Seed(visit(1)), ops.Item(visit(2)), ops.Packed(ops.Item(visit(3)), ops.Item(visit(4)))...)
}
func Direct(n int) []int {
	x := ops.Seed(n)
	first, second := ops.InspectPair(x, ops.Packed(ops.Item(n), nil)...)
	dst := make(chan int, 1)
	ops.InspectInto(dst, ops.Packed(ops.Item(n), ops.Missing())...)
	empty := ops.EmptyViews()
	return []int{ops.Number(first), second, <-dst,
		ops.Inspect(ops.Packed(ops.Item(n), ops.Missing(), nil)...),
		ops.Inspect(empty...),
		ops.Inspect(),
		ops.Inspect(ops.Packed()...),
		ops.Inspect(ops.Views(n)...),
		ops.Number(ops.Many(x, ops.Packed(ops.Item(n), nil)...)),
		ops.InspectHead(x, ops.Item(n+1), empty...),
		ops.InspectFixed[int](n, x, ops.Packed(ops.Item(n))...),
		ops.InspectPublic(n, ops.Packed(ops.Item(n))...),
		ops.InspectCallback(ops.Twice, x, empty...),
		ops.WithReader(identity, ops.Packed(ops.Item(n))...),
	}
}
func DirectOrder(mode int, visit func(int) int) int {
	switch mode {
	case 0:
		return ops.Inspector(visit)(ops.Packed(ops.Item(visit(2)), ops.Missing(), ops.Item(visit(3)))...)
	case 1:
		return ops.NilInspector()(ops.Packed(ops.Item(visit(1)), ops.Item(visit(2)))...)
	case 2:
		return ops.Inspector(visit)(ops.EmptyViews()...)
	}
	dst := make(chan int, 1)
	go ops.InspectInto(dst, ops.Packed(ops.Item(visit(1)), ops.Item(visit(2)))...)
	snapshot := visit(3)
	return snapshot + <-dst
}
func DeferredOrder(mode int, visit func(int) int) int {
	defer visit(90)
	switch mode {
	case 0:
		defer ops.RecoverViews(visit)
		defer ops.RecoverViews(visit, ops.EmptyViews()...)
		defer ops.RecoverViews(visit, ops.Packed(ops.Item(visit(2)), ops.Missing(), nil)...)
		visit(3)
		return 4
	case 1:
		defer ops.RecoveryFactory(visit)(visit, ops.Packed(ops.Item(visit(2)))...)
		visit(3)
		ops.Raise(41)
	}
	defer ops.RecoverViews(visit, ops.EmptyViews()...)
	defer ops.NilInspector()(ops.EmptyViews()...)
	visit(4)
	return 6
}
func FramedDefer(mode int, visit func(int) int) int {
	defer visit(90)
	defer ops.RecoverViews(visit, ops.EmptyViews()...)
	defer visit(85)
	visit(80)
	defer ops.DeferredGeneric(visit, ops.Seed(visit(1)), ops.Item(visit(2)), ops.Twice, ops.Packed(ops.Item(visit(3)), nil)...)
	visit(4)
	if mode == 1 { ops.Raise(42) }
	return 8
}
`
	const comparison = `package taskinputs_test

import (
	"fmt"
	"reflect"
	"testing"

	g "private-task-interfaces.test"
	r "private-task-interfaces.test/reference"
)

type outcome struct {
	value int
	trace []int
	panicText string
}

func observe(run func(int, func(int) int) int, bits, panicAt int) (result outcome) {
	defer func() {
		if p := recover(); p != nil {
			result.panicText = fmt.Sprint(p)
		}
	}()
	result.value = run(bits, func(step int) int {
		result.trace = append(result.trace, step)
		if step == panicAt { panic(step) }
		return step
	})
	return result
}

func TestInputs(t *testing.T) {
	for n := -130; n <= 130; n++ {
		if got, want := g.Run(n), r.Run(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("n=%d: %v want %v", n, got, want)
		}
		if got, want := g.Direct(n), r.Direct(n); !reflect.DeepEqual(got, want) {
			t.Fatalf("direct n=%d: %v want %v", n, got, want)
		}
	}
	for _, bits := range []int{-1, 0, 1, 7, 8, 64} {
		for panicAt := 0; panicAt <= 3; panicAt++ {
			if got, want := observe(g.Order, bits, panicAt), observe(r.Order, bits, panicAt); !reflect.DeepEqual(got, want) {
				t.Fatalf("bits=%d panicAt=%d: %+v want %+v", bits, panicAt, got, want)
			}
		}
	}
	for mode := 0; mode <= 1; mode++ {
		for panicAt := 0; panicAt <= 4; panicAt++ {
			if got, want := observe(g.LiteralOrder, mode, panicAt), observe(r.LiteralOrder, mode, panicAt); !reflect.DeepEqual(got, want) {
				t.Fatalf("literal mode=%d panicAt=%d: %+v want %+v", mode, panicAt, got, want)
			}
		}
	}
	for mode := 0; mode <= 3; mode++ {
		for panicAt := 0; panicAt <= 3; panicAt++ {
			if got, want := observe(g.DirectOrder, mode, panicAt), observe(r.DirectOrder, mode, panicAt); !reflect.DeepEqual(got, want) {
				t.Fatalf("direct mode=%d panicAt=%d: %+v want %+v", mode, panicAt, got, want)
			}
		}
	}
	for _, panicAt := range []int{0, 1, 2, 3, 4, 80} {
		for mode := 0; mode <= 2; mode++ {
			if got, want := observe(g.DeferredOrder, mode, panicAt), observe(r.DeferredOrder, mode, panicAt); !reflect.DeepEqual(got, want) {
				t.Fatalf("defer mode=%d panicAt=%d: %+v want %+v", mode, panicAt, got, want)
			}
		}
		for mode := 0; mode <= 1; mode++ {
			if got, want := observe(g.FramedDefer, mode, panicAt), observe(r.FramedDefer, mode, panicAt); !reflect.DeepEqual(got, want) {
				t.Fatalf("framed defer mode=%d panicAt=%d: %+v want %+v", mode, panicAt, got, want)
			}
		}
	}
}
`
	runGeneratedGoDifferentialTestInExistingModule(t, root, "private-task-interfaces.test", generated.GoSource, reference, comparison, nil, nil)
}
