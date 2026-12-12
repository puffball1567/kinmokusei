package compiler

import "testing"

func TestUpstreamGo123MethodSetTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/methodsets.go",
			topic:    "receivers",
			goSetup: `
type Meter struct { Value int }
func (m Meter) Read() int { return m.Value }
func (m *Meter) Add(n int) { m.Value += n }
func fresh() Meter { return Meter{Value: 4} }
func pointed() *Meter { m := fresh(); return &m }
type ValueWrap struct { Meter }
type PointerWrap struct { *Meter }
type DoubleWrap struct { ValueWrap }
type Alias = Meter
`,
			kmSetup: `
struct Meter {
  public Value: int;
  public function Read(): int { return this.Value; }
  public pointer function Add(n: int): void { this.Value += n; }
}
function fresh(): Meter { return Meter{Value: 4}; }
function pointed(): *Meter { let m = fresh(); return &m; }
struct ValueWrap { Meter; }
struct PointerWrap { *Meter; }
struct DoubleWrap { ValueWrap; }
alias Alias = Meter;
`,
			cases: []upstreamGoTypeCase{
				{"value method expression takes a value", `var _ func(Meter) int = Meter.Read`, `const read: (m: Meter) => int = Meter.Read;`, "", ""},
				{"value method expression can take a pointer explicitly", `var _ func(*Meter) int = (*Meter).Read`, `const read: (m: *Meter) => int = (*Meter).Read;`, "", ""},
				{"pointer method expression takes a pointer", `var _ func(*Meter, int) = (*Meter).Add`, `const add: (m: *Meter, n: int) => void = (*Meter).Add;`, "", ""},
				{"pointer method expression rejects a value receiver", `_ = Meter.Add // want-error`, `_ = Meter.Add; // want-error`, "needs pointer receiver", "no instance method"},
				{"alias preserves explicit pointer method", `var _ func(*Alias, int) = (*Alias).Add`, `const add: (m: *Alias, n: int) => void = (*Alias).Add;`, "", ""},
				{"field is not a method expression", `_ = Meter.Value // want-error`, `_ = Meter.Value; // want-error`, "has no method Value\noperand for field selector Value must be value of type Meter", "no instance method"},
				{"method value implicitly addresses a local", `m := fresh(); var _ func(int) = m.Add`, `let m = fresh(); const add: (n: int) => void = m.Add;`, "", ""},
				{"value method may bind to temporary", `var _ func() int = fresh().Read`, `const read: () => int = fresh().Read;`, "", ""},
				{"pointer method may bind to pointer call result", `var _ func(int) = pointed().Add`, `const add: (n: int) => void = pointed().Add;`, "", ""},
				{"pointer method cannot bind to temporary value", `_ = fresh().Add // want-error`, `_ = fresh().Add; // want-error`, "pointer method", "requires an addressable"},
				{"pointer method cannot be called on temporary value", `fresh().Add(1) // want-error`, `fresh().Add(1); // want-error`, "pointer method", "requires an addressable"},
				{"slice element can bind pointer method", `var _ func(int) = []Meter{fresh()}[0].Add`, `const add: (n: int) => void = [fresh()][0].Add;`, "", ""},
				{"map element can bind value method", `m := make(map[int]Meter); var _ func() int = m[1].Read`, `const m = make[Map<int, Meter>](); const read: () => int = m[1].Read;`, "", ""},
				{"map element cannot bind pointer method", `m := make(map[int]Meter); _ = m[1].Add // want-error`, `const m = make[Map<int, Meter>](); _ = m[1].Add; // want-error`, "pointer method", "requires an addressable"},
				{"indexed local array element is addressable", `a := [1]Meter{fresh()}; var _ func(int) = a[0].Add`, `let a: [1]Meter = [fresh()]; const add: (n: int) => void = a[0].Add;`, "", ""},
				{"value embedding promotes a value method expression", `var _ func(ValueWrap) int = ValueWrap.Read`, `const read: (m: ValueWrap) => int = ValueWrap.Read;`, "", ""},
				{"value embedding requires outer pointer for pointer expression", `_ = ValueWrap.Add // want-error`, `_ = ValueWrap.Add; // want-error`, "needs pointer receiver", "no instance method"},
				{"pointer expression crosses multiple value embeddings", `var _ func(*DoubleWrap, int) = (*DoubleWrap).Add`, `const add: (m: *DoubleWrap, n: int) => void = (*DoubleWrap).Add;`, "", ""},
				{"pointer embedding promotes pointer method to value set", `var _ func(PointerWrap, int) = PointerWrap.Add`, `const add: (m: PointerWrap, n: int) => void = PointerWrap.Add;`, "", ""},
				{"value wrapper temporary cannot call promoted pointer method", `ValueWrap{Meter: fresh()}.Add(1) // want-error`, `ValueWrap{Meter: fresh()}.Add(1); // want-error`, "pointer method", "requires an addressable"},
				{"pointer wrapper temporary can call promoted pointer method", `PointerWrap{Meter: pointed()}.Add(1)`, `PointerWrap{Meter: pointed()}.Add(1);`, "", ""},
			},
		},
		{
			upstream: "check/methodsets.go",
			topic:    "interfaces",
			goSetup: `
type Readable interface { Read() int }
type Adjustable interface { Readable; Add(int) }
type Counter struct{}
func (Counter) Read() int { return 1 }
func (*Counter) Add(int) {}
type Box struct { Counter }
type PointerBox struct { *Counter }
type Relay struct { Readable }
type Other struct{}
func (Other) Read() int { return 2 }
type Ambiguous struct { Counter; Other }
type Override struct { Counter; Other }
func (Override) Read() int { return 3 }
func acceptsRead[T Readable](T) {}
func acceptsBoth[T Adjustable](T) {}
`,
			kmSetup: `
interface Readable { function Read(): int; }
interface Adjustable extends Readable { function Add(n: int): void; }
struct Counter {
  public function Read(): int { return 1; }
  public pointer function Add(n: int): void {}
}
struct Box { Counter; }
struct PointerBox { *Counter; }
struct Relay { Readable; }
struct Other { public function Read(): int { return 2; } }
struct Ambiguous { Counter; Other; }
struct Override { Counter; Other; public function Read(): int { return 3; } }
function acceptsRead<T extends Readable>(value: T): void {}
function acceptsBoth<T extends Adjustable>(value: T): void {}
`,
			cases: []upstreamGoTypeCase{
				{"interface method expression has interface receiver", `var _ func(Readable) int = Readable.Read`, `const read: (v: Readable) => int = Readable.Read;`, "", ""},
				{"interface method expression can name inherited member", `var _ func(Adjustable) int = Adjustable.Read`, `const read: (v: Adjustable) => int = Adjustable.Read;`, "", ""},
				{"pointer to interface has no method expression", `_ = (*Readable).Read // want-error`, `_ = (*Readable).Read; // want-error`, "pointer to interface", "cannot be used as a Go pointer target"},
				{"embedded interface method promotes to outer value", `var _ func(Relay) int = Relay.Read`, `const read: (v: Relay) => int = Relay.Read;`, "", ""},
				{"value embedding retains value method for interface", `acceptsRead(Box{})`, `acceptsRead(Box{Counter: Counter{}});`, "", ""},
				{"value embedding does not add pointer method to interface set", `acceptsBoth(Box{}) // want-error`, `acceptsBoth(Box{Counter: Counter{}}); // want-error`, "pointer receiver", "type parameter constraint"},
				{"pointer to value embedder satisfies interface", `m := Box{}; acceptsBoth(&m)`, `let m = Box{Counter: Counter{}}; acceptsBoth(&m);`, "", ""},
				{"pointer embedder value satisfies interface", `m := Counter{}; acceptsBoth(PointerBox{Counter: &m})`, `let m = Counter{}; acceptsBoth(PointerBox{Counter: &m});`, "", ""},
				{"same depth receiver methods are ambiguous", `m := Ambiguous{}; _ = m.Read() // want-error`, `let m = Ambiguous{Counter: Counter{}, Other: Other{}}; _ = m.Read(); // want-error`, "ambiguous selector", "ambiguous promoted"},
				{"outer method resolves same depth ambiguity", `acceptsRead(Override{})`, `acceptsRead(Override{Counter: Counter{}, Other: Other{}});`, "", ""},
			},
		},
	})
}
