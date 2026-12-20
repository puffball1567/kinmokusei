package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecursiveAliasesMatchIndependentGo(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "aliases.km")
	const source = `
alias Link = *Node;
type Node = distinct [1]Link;
alias Children = Tree[];
type Tree = distinct [1]Children;
alias Visit = (node:Visitor)=>int;
type Visitor = distinct [1]Visit;
alias GenericLink<T> = *GenericNode<T>;
type GenericNode<T> = distinct [1]GenericLink<T>;

function PointerBehavior(): boolean {
  let node:Node=[nil];
  node[0]=&node;
  const ptr:Link=node[0];
  return ptr === &node && (*ptr)[0] === ptr;
}
function SliceBehavior(): int {
  let node:Tree=[[]];
  let child:Tree=[[]];
  node[0]=append(node[0],child);
  let view:Children=node[0];
  view[0][0]=append(view[0][0],child,child);
  return len(node[0])*10+len(node[0][0][0]);
}
function FunctionBehavior(): int {
  const leaf:Visitor=[(node:Visitor):int=>7];
  const first:Visitor=[(node:Visitor):int=>node[0](leaf)+3];
  return first[0](leaf);
}
function GenericBehavior<T>(): boolean {
  let node:GenericNode<T>=[nil];
  node[0]=&node;
  const ptr:GenericLink<T>=node[0];
  return (*ptr)[0] === &node;
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	generated, diagnostics, err := EmitGo([]string{path}, "recursivealias")
	if err != nil || len(diagnostics) != 0 {
		t.Fatalf("emit recursive alias package: %v %v", err, diagnostics)
	}

	const reference = `package reference

type Link = *Node
type Node [1]Link
type Children = []Tree
type Tree [1]Children
type Visit = func(Visitor) int
type Visitor [1]Visit
type GenericNode[T any] [1]*GenericNode[T]

func PointerBehavior() bool {
  var node Node
  node[0] = &node
  ptr := node[0]
  return ptr == &node && (*ptr)[0] == ptr
}
func SliceBehavior() int {
  var node, child Tree
  node[0] = append(node[0], child)
  view := node[0]
  view[0][0] = append(view[0][0], child, child)
  return len(node[0])*10 + len(node[0][0][0])
}
func FunctionBehavior() int {
  leaf := Visitor{func(Visitor) int { return 7 }}
  first := Visitor{func(node Visitor) int { return node[0](leaf) + 3 }}
  return first[0](leaf)
}
func GenericBehavior[T any]() bool {
  var node GenericNode[T]
  node[0] = &node
  return (*node[0])[0] == &node
}
`
	const comparison = `package recursivealias_test

import (
  "testing"
  generated "recursive-alias.test"
  "recursive-alias.test/reference"
)

func TestRecursiveAliasBehavior(t *testing.T) {
  if got, want := generated.PointerBehavior(), reference.PointerBehavior(); got != want || !got {
    t.Errorf("pointer identity = %t, handwritten Go = %t, want true", got, want)
  }
  if got, want := generated.GenericBehavior[int](), reference.GenericBehavior[int](); got != want || !got {
    t.Errorf("generic int identity = %t, handwritten Go = %t, want true", got, want)
  }
  if got, want := generated.GenericBehavior[bool](), reference.GenericBehavior[bool](); got != want || !got {
    t.Errorf("generic bool identity = %t, handwritten Go = %t, want true", got, want)
  }
  if got, want := generated.SliceBehavior(), reference.SliceBehavior(); got != want || got != 12 {
    t.Errorf("slice mutation = %d, handwritten Go = %d, want 12", got, want)
  }
  if got, want := generated.FunctionBehavior(), reference.FunctionBehavior(); got != want || got != 10 {
    t.Errorf("function dispatch = %d, handwritten Go = %d, want 10", got, want)
  }
}
`
	runGeneratedGoDifferentialTest(t, root, "recursive-alias.test", generated, reference, comparison)
}
