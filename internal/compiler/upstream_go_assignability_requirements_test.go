package compiler

import (
	"strings"
	"testing"
)

// Equivalent source signatures exercise Go's assignment rules through
// implicit returns. Explicit conversions could hide an assignability bug.
func TestUpstreamGo123AssignabilityRequirements(t *testing.T) {
	t.Parallel()

	const goSetup = `
type Count int
type List []int
type OtherList []int
type Row [2]int
type Index map[int]int
type Ptr *int
type Transform func(int) int
type Queue chan int
type Receiver <-chan int
type Sender chan<- int
type Slices interface{ ~[]int }
type Maps interface{ ~map[int]int }
type Rows interface{ ~[2]int }
type Pointers interface{ ~*int }
type Transforms interface{ ~func(int) int }
type Queues interface{ ~chan int }
type ExactlyQueue interface{ Queue }
type ExactlySender interface{ Sender }
type Readable interface{ ~chan int | ~<-chan int }
type MixedQueues interface{ ~chan int | ~chan byte }
type Contract interface{ Size() int }
`
	const kmSetup = `
type Count = distinct int;
type List = distinct int[];
type OtherList = distinct int[];
type Row = distinct [2]int;
type Index = distinct Map<int,int>;
type Ptr = distinct *int;
type Transform = distinct (n:int)=>int;
type Queue = distinct GoChannel<int>;
type Receiver = distinct GoReceiveChannel<int>;
type Sender = distinct GoSendChannel<int>;
constraint Slices = ~int[];
constraint Maps = ~Map<int,int>;
constraint Rows = ~[2]int;
constraint Pointers = ~*int;
constraint Transforms = ~(n:int)=>int;
constraint Queues = ~GoChannel<int>;
constraint ExactlyQueue = Queue;
constraint ExactlySender = Sender;
constraint Readable = ~GoChannel<int> | ~GoReceiveChannel<int>;
constraint MixedQueues = ~GoChannel<int> | ~GoChannel<byte>;
interface Contract { function Size(): int; }
`
	tests := []struct {
		name, goSignature, kmSignature string
		accept                         bool
	}{
		{"identical type parameter", "[T any](v T) T", "<T>(v:T):T", true},
		{"independent type parameters", "[S,D Slices](v S) D", "<S extends Slices,D extends Slices>(v:S):D", false},
		{"named integer to int", "(v Count) int", "(v:Count):int", false},
		{"int to named integer", "(v int) Count", "(v:int):Count", false},
		{"named slice to unnamed", "(v List) []int", "(v:List):int[]", true},
		{"unnamed slice to named", "(v []int) List", "(v:int[]):List", true},
		{"second named slice", "(v List) OtherList", "(v:List):OtherList", false},
		{"named array to unnamed", "(v Row) [2]int", "(v:Row):[2]int", true},
		{"unnamed array to named", "(v [2]int) Row", "(v:[2]int):Row", true},
		{"different array length", "(v Row) [3]int", "(v:Row):[3]int", false},
		{"named map to unnamed", "(v Index) map[int]int", "(v:Index):Map<int,int>", true},
		{"unnamed map to named", "(v map[int]int) Index", "(v:Map<int,int>):Index", true},
		{"named pointer to unnamed", "(v Ptr) *int", "(v:Ptr):*int", true},
		{"unnamed pointer to named", "(v *int) Ptr", "(v:*int):Ptr", true},
		{"named callback to unnamed", "(v Transform) func(int)int", "(v:Transform):(n:int)=>int", true},
		{"unnamed callback to named", "(v func(int)int) Transform", "(v:(n:int)=>int):Transform", true},
		{"unnamed slice to constrained target", "[T Slices](v []int) T", "<T extends Slices>(v:int[]):T", true},
		{"constrained source to unnamed slice", "[T Slices](v T) []int", "<T extends Slices>(v:T):int[]", true},
		{"constrained source to named slice", "[T Slices](v T) List", "<T extends Slices>(v:T):List", false},
		{"unnamed map to constrained target", "[T Maps](v map[int]int) T", "<T extends Maps>(v:Map<int,int>):T", true},
		{"unnamed array to constrained target", "[T Rows](v [2]int) T", "<T extends Rows>(v:[2]int):T", true},
		{"unnamed pointer to constrained target", "[T Pointers](v *int) T", "<T extends Pointers>(v:*int):T", true},
		{"constrained source to unnamed pointer", "[T Pointers](v T) *int", "<T extends Pointers>(v:T):*int", true},
		{"unnamed callback to constrained target", "[T Transforms](v func(int)int) T", "<T extends Transforms>(v:(n:int)=>int):T", true},
		{"constrained source to unnamed callback", "[T Transforms](v T) func(int)int", "<T extends Transforms>(v:T):(n:int)=>int", true},
		{"unnamed slice to unconstrained target", "[T any](v []int) T", "<T>(v:int[]):T", false},
		{"named bidirectional to unnamed receive", "(v Queue) <-chan int", "(v:Queue):GoReceiveChannel<int>", true},
		{"named bidirectional to unnamed send", "(v Queue) chan<- int", "(v:Queue):GoSendChannel<int>", true},
		{"unnamed bidirectional to named receive", "(v chan int) Receiver", "(v:GoChannel<int>):Receiver", true},
		{"unnamed bidirectional to named send", "(v chan int) Sender", "(v:GoChannel<int>):Sender", true},
		{"named bidirectional to named receive", "(v Queue) Receiver", "(v:Queue):Receiver", false},
		{"named bidirectional to named send", "(v Queue) Sender", "(v:Queue):Sender", false},
		{"receive-only to bidirectional", "(v <-chan int) chan int", "(v:GoReceiveChannel<int>):GoChannel<int>", false},
		{"send-only to receive-only", "(v chan<- int) <-chan int", "(v:GoSendChannel<int>):GoReceiveChannel<int>", false},
		{"channel element identity", "(v chan Count) <-chan int", "(v:GoChannel<Count>):GoReceiveChannel<int>", false},
		{"unnamed channel to bounded channel", "[T Queues](v chan int) T", "<T extends Queues>(v:GoChannel<int>):T", true},
		{"named channel to bounded channel", "[T Queues](v Queue) T", "<T extends Queues>(v:Queue):T", false},
		{"unnamed channel to exact named bound", "[T ExactlyQueue](v chan int) T", "<T extends ExactlyQueue>(v:GoChannel<int>):T", true},
		{"receive directional source bound", "[T Readable](v T) <-chan int", "<T extends Readable>(v:T):GoReceiveChannel<int>", true},
		{"bound with incompatible channel element", "[T MixedQueues](v T) chan int", "<T extends MixedQueues>(v:T):GoChannel<int>", false},
		{"unnamed channel to mixed channel bound", "[T MixedQueues](v chan int) T", "<T extends MixedQueues>(v:GoChannel<int>):T", false},
		{"unnamed channel to exact send bound", "[T ExactlySender](v chan int) T", "<T extends ExactlySender>(v:GoChannel<int>):T", true},
		{"constrained channel to unnamed channel", "[T Queues](v T) chan int", "<T extends Queues>(v:T):GoChannel<int>", true},
		{"constrained channel to named channel", "[T Queues](v T) Queue", "<T extends Queues>(v:T):Queue", false},
		{"constrained source to empty interface", "[T Readable](v T) any", "<T extends Readable>(v:T):interface{}", true},
		{"interface value to unknown implementor", "[T Contract](v Contract) T", "<T extends Contract>(v:Contract):T", false},
		{"constrained value to interface", "[T Contract](v T) Contract", "<T extends Contract>(v:T):Contract", true},
	}
	groups := make([]upstreamGoTypeGroup, 0, len(tests))
	for _, tc := range tests {
		pair := upstreamGoTypeCase{name: "return"}
		marker := ""
		if !tc.accept {
			marker = " // want-error"
			pair.goError = "cannot use"
			pair.kmError = "cannot use"
		}
		groups = append(groups, upstreamGoTypeGroup{
			upstream: "spec/assignability.go",
			topic:    tc.name,
			goSetup:  goSetup + "func assign" + tc.goSignature + " {\nreturn v" + marker + "\n}",
			kmSetup:  kmSetup + "function assign" + tc.kmSignature + " {\nreturn v;" + marker + "\n}",
			cases:    []upstreamGoTypeCase{pair},
		})
	}
	runUpstreamGoTypeChecks(t, groups)
}

func TestUpstreamGo123NilAndConstantAssignments(t *testing.T) {
	t.Parallel()

	const goSetup = `
type Tiny interface{ ~int8 | ~int16 }
type Wide interface{ ~int64 }
type Octet interface{ ~uint8 | ~uint16 }
type Reference interface{ ~[]int | ~map[int]int | ~*int | ~chan int }
type Mixed interface{ ~[]int | ~[2]int }
type Selectable interface{ Size() int }
type NamedMap map[int]int
type NamedArray [2]int
type NamedPointer *int
`
	const kmSetup = `
constraint Tiny = ~int8 | ~int16;
constraint Wide = ~int64;
constraint Octet = ~uint8 | ~uint16;
constraint Reference = ~int[] | ~Map<int,int> | ~*int | ~GoChannel<int>;
constraint Mixed = ~int[] | ~[2]int;
interface Selectable { function Size(): int; }
type NamedMap = distinct Map<int,int>;
type NamedArray = distinct [2]int;
type NamedPointer = distinct *int;
`
	tests := []struct{ name, goDecl, kmDecl, goError, kmError string }{
		{"nil slice", "() []int { return nil }", "():int[] { return nil; }", "", ""},
		{"nil named map", "() NamedMap { return nil }", "():NamedMap { return nil; }", "", ""},
		{"nil named pointer", "() NamedPointer { return nil }", "():NamedPointer { return nil; }", "", ""},
		{"nil receive channel", "() <-chan int { return nil }", "():GoReceiveChannel<int> { return nil; }", "", ""},
		{"nil send channel", "() chan<- int { return nil }", "():GoSendChannel<int> { return nil; }", "", ""},
		{"nil union of reference types", "[T Reference]() T { return nil }", "<T extends Reference>():T { return nil; }", "", ""},
		{"nil mixed reference and value union", "[T Mixed]() T { return nil }", "<T extends Mixed>():T { return nil; }", "cannot use nil", "cannot use nil"},
		{"nil unconstrained parameter", "[T any]() T { return nil }", "<T>():T { return nil; }", "cannot use nil", "cannot use nil"},
		{"nil method bound", "[T Selectable]() T { return nil }", "<T extends Selectable>():T { return nil; }", "cannot use nil", "cannot use nil"},
		{"nil scalar", "() int { return nil }", "():int { return nil; }", "cannot use nil", "cannot use nil"},
		{"nil named array", "() NamedArray { return nil }", "():NamedArray { return nil; }", "cannot use nil", "cannot use nil"},
		{"typed int for constrained target", "[T Tiny](v int) T { return v }", "<T extends Tiny>(v:int):T { return v; }", "cannot use", "cannot use"},
		{"signed union minimum", "[T Tiny]() T { return -1 << 7 }", "<T extends Tiny>():T { return -1 << 7; }", "", ""},
		{"signed union maximum", "[T Tiny]() T { return 1<<7 - 1 }", "<T extends Tiny>():T { return 1<<7 - 1; }", "", ""},
		{"signed union underflow", "[T Tiny]() T { return -1<<7 - 1 }", "<T extends Tiny>():T { return -1<<7 - 1; }", "cannot use", "cannot be represented"},
		{"signed union overflow", "[T Tiny]() T { return 1<<7 }", "<T extends Tiny>():T { return 1<<7; }", "cannot use", "cannot be represented"},
		{"signed wide minimum", "[T Wide]() T { return -1 << 63 }", "<T extends Wide>():T { return -1 << 63; }", "", ""},
		{"signed wide maximum", "[T Wide]() T { return 1<<63 - 1 }", "<T extends Wide>():T { return 1<<63 - 1; }", "", ""},
		{"unsigned union maximum", "[T Octet]() T { return 255 }", "<T extends Octet>():T { return 255; }", "", ""},
		{"unsigned union negative", "[T Octet]() T { return -1 }", "<T extends Octet>():T { return -1; }", "cannot use", "cannot be represented"},
		{"unsigned union overflow", "[T Octet]() T { return 256 }", "<T extends Octet>():T { return 256; }", "cannot use", "cannot be represented"},
	}
	groups := make([]upstreamGoTypeGroup, 0, len(tests))
	for _, tc := range tests {
		goDecl := strings.Replace(tc.goDecl, " { return ", " {\nreturn ", 1)
		kmDecl := strings.Replace(tc.kmDecl, " { return ", " {\nreturn ", 1)
		marker := ""
		if tc.goError != "" {
			marker = " // want-error"
		}
		groups = append(groups, upstreamGoTypeGroup{
			upstream: "spec/assignability.go",
			topic:    tc.name,
			goSetup:  goSetup + "func assign" + strings.TrimSuffix(goDecl, " }") + marker + "\n}",
			kmSetup:  kmSetup + "function assign" + strings.TrimSuffix(kmDecl, " }") + marker + "\n}",
			cases:    []upstreamGoTypeCase{{name: "return", goError: tc.goError, kmError: tc.kmError}},
		})
	}
	runUpstreamGoTypeChecks(t, groups)
}
