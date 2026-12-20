package compiler

import "testing"

func TestUpstreamGo123ChannelTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{
		{
			upstream: "check/stmt0.go",
			topic:    "direction-and-select",
			goSetup: `
type Item int
type Queue chan Item
func from(queue <-chan Item) {}
func into(queue chan<- Item) {}
`,
			kmSetup: `
type Item = distinct int
type Queue = distinct GoChannel<Item>
function readEnd(queue: GoReceiveChannel<Item>): void {}
function writeEnd(queue: GoSendChannel<Item>): void {}
`,
			cases: []upstreamGoTypeCase{
				{"named bidirectional channel can be passed to a receiver", `var queue Queue; from(queue)`, `const queue: Queue = nil; readEnd(queue);`, "", ""},
				{"named bidirectional channel can be passed to a sender", `var queue Queue; into(queue)`, `const queue: Queue = nil; writeEnd(queue);`, "", ""},
				{"send uses the defined element as constant context", `var queue chan<- Item; queue <- 9`, `const queue: GoSendChannel<Item> = nil; queue <- 9;`, "", ""},
				{"send rejects typed int for a defined element", `var queue chan<- Item; var value int; queue <- value // want-error`, `const queue: GoSendChannel<Item> = nil; let value: int = 0; queue <- value; // want-error`, "in send", "Item"},
				{"scalar is not a send target", `var value int; value <- 5 // want-error`, `const value: int = 0; value <- 5; // want-error`, "cannot send", "channel send requires a Go channel"},
				{"receive-only channel cannot send", `var queue <-chan int; queue <- 5 // want-error`, `const queue: GoReceiveChannel<int> = nil; queue <- 5; // want-error`, "receive-only channel", "receive-only channel"},
				{"receive-only channel cannot be passed to a sender", `var queue <-chan Item; into(queue) // want-error`, `const queue: GoReceiveChannel<Item> = nil; writeEnd(queue); // want-error`, "cannot use", "GoSendChannel"},
				{"send-only channel cannot be read", `var queue chan<- int; _ = <-queue // want-error`, `const queue: GoSendChannel<int> = nil; _ = <-queue; // want-error`, "send-only channel", "send-only channel"},
				{"checked receive keeps both result types", `var queue <-chan Item; var value Item; var open bool; value, open = <-queue; _, _ = value, open`, `const queue: GoReceiveChannel<Item> = nil; let value: Item = Item(0); let open = false; [value, open] = <-queue;`, "", ""},
				{"checked receive rejects a nonboolean presence target", `var queue <-chan Item; var present int; _, present = <-queue; _ = present // want-error`, `const queue: GoReceiveChannel<Item> = nil; let present: int = 0; [_, present] = <-queue; // want-error`, "bool", "boolean"},
				{"checked receive can discard the element", `var queue <-chan int; _, open := <-queue; _ = open`, `const queue: GoReceiveChannel<int> = nil; const [_, open] = <-queue;`, "", ""},
				{"receive-only channel can be ranged", `var queue <-chan Item; for value := range queue { var _ Item = value }`, `const queue: GoReceiveChannel<Item> = nil; for (const value of queue) { const n: Item = value; }`, "", ""},
				{"send-only channel cannot be ranged", `var queue chan<- int; for range queue {} // want-error`, `const queue: GoSendChannel<int> = nil; for (const value of queue) {} // want-error`, "receive from send-only channel", "range over send-only channel"},
				{"channel range cannot bind two values", `var queue <-chan int; for a, b := range queue { _, _ = a, b } // want-error`, `const queue: GoReceiveChannel<int> = nil; for (const [a, b] of queue) {} // want-error`, "permits only one iteration variable", "requires exactly one binding"},
				{"empty select is valid", `select {}`, `select {}`, "", ""},
				{"checked select receive binds both results", `var queue <-chan Item; select { case value, open := <-queue: var _ Item = value; var _ bool = open; default: }`, `const queue: GoReceiveChannel<Item> = nil; select { case const [value, open] = <-queue { const n: Item = value; const found: boolean = open; } default {} }`, "", ""},
				{"select send uses element type context", `var queue chan<- Item; select { case queue <- 9: default: }`, `const queue: GoSendChannel<Item> = nil; select { case queue <- 9 {} default {} }`, "", ""},
				{"direction check applies inside select receive", `var queue chan<- int; select { case <-queue: default: } // want-error`, `const queue: GoSendChannel<int> = nil; select { case <-queue {} default {} } // want-error`, "send-only channel", "send-only channel"},
				{"direction check applies inside select send", `var queue <-chan int; select { case queue <- 9: default: } // want-error`, `const queue: GoReceiveChannel<int> = nil; select { case queue <- 9 {} default {} } // want-error`, "receive-only channel", "receive-only channel"},
				{"duplicate select defaults are rejected", `select { default: default: } // want-error`, `select { default {} default {} } // want-error`, "multiple defaults", "default"},
			},
		},
		{
			upstream: "check/stmt0.go",
			topic:    "single select receive store targets",
			goSetup: `
type Code byte
type Cell struct{ Value Code }
type Link struct{ *Cell }
type Row [2]Code
var queue <-chan Code
var raw <-chan byte
func offset()int{return 0}
func row()Row{return Row{1,2}}
func pointer()*Row{v:=row();return &v}
func cell()Cell{return Cell{1}}
func link()Link{v:=cell();return Link{&v}}
`,
			kmSetup: `
type Code = distinct byte;
struct Cell { public Value:Code; }
struct Link { *Cell; }
type Row = distinct [2]Code;
const queue:GoReceiveChannel<Code>=nil;
const raw:GoReceiveChannel<byte>=nil;
function offset():int{return 0;}
function row():Row{return [1,2];}
function pointer():*Row{let v=row();return &v;}
function cell():Cell{return Cell{Value:1};}
function link():Link{let v=cell();return Link{Cell:&v};}
`,
			cases: []upstreamGoTypeCase{
				{"explicit array pointer dereference", `select{case (*pointer())[offset()]=<-queue: default:}`, `select{case (*pointer())[offset()]=<-queue{} default{}}`, "", ""},
				{"promoted pointer field", `select{case link().Value=<-queue: default:}`, `select{case link().Value=<-queue{} default{}}`, "", ""},
				{"explicit embedded field path", `select{case link().Cell.Value=<-queue: default:}`, `select{case link().Cell.Value=<-queue{} default{}}`, "", ""},
				{"indexed value struct field", `v:=[]Cell{cell()};select{case v[offset()].Value=<-queue: default:}`, `const v=[cell()];select{case v[offset()].Value=<-queue{} default{}}`, "", ""},
				{"nested slice element", `v:=[][]Code{{1}};select{case v[offset()][offset()]=<-queue: default:}`, `const v:Code[][]=[[1]];select{case v[offset()][offset()]=<-queue{} default{}}`, "", ""},
				{"runtime shift index context", `select{case pointer()[1.0<<offset()]=<-queue: default:}`, `select{case pointer()[1.0<<offset()]=<-queue{} default{}}`, "", ""},
				{"narrow map key context", `m:=map[byte]Code{};select{case m[255]=<-queue: default:}`, `const m:Map<byte,Code>={};select{case m[255]=<-queue{} default{}}`, "", ""},
				{"nil map can be selected as target", `var m map[int]Code;select{case m[offset()]=<-queue: default:}`, `const m:Map<int,Code>=nil;select{case m[offset()]=<-queue{} default{}}`, "", ""},
				{"returned array is not addressable", `select{case row()[offset()]=<-queue: default:} // want-error`, `select{case row()[offset()]=<-queue{} default{}} // want-error`, "cannot assign", "not assignable"},
				{"returned record is not addressable", `select{case cell().Value=<-queue: default:} // want-error`, `select{case cell().Value=<-queue{} default{}} // want-error`, "cannot assign", "not assignable"},
				{"constant index out of bounds", `select{case pointer()[2]=<-queue: default:} // want-error`, `select{case pointer()[2]=<-queue{} default{}} // want-error`, "out of bounds", "out of bounds"},
				{"typed integer mismatch in field", `select{case link().Value=<-raw: default:} // want-error`, `select{case link().Value=<-raw{} default{}} // want-error`, "cannot use", "cannot use"},
				{"map key width overflow", `m:=map[byte]Code{};select{case m[256]=<-queue: default:} // want-error`, `const m:Map<byte,Code>={};select{case m[256]=<-queue{} default{}} // want-error`, "overflows", "overflows"},
				{"string index is read-only", `s:="hi";select{case s[offset()]=<-raw: default:} // want-error`, `const s=b"hi";select{case s[offset()]=<-raw{} default{}} // want-error`, "cannot assign", "not assignable"},
				{"map struct field is a copy", `m:=map[int]Cell{};select{case m[offset()].Value=<-queue: default:} // want-error`, `const m:Map<int,Cell>={};select{case m[offset()].Value=<-queue{} default{}} // want-error`, "cannot assign", "not assignable"},
			},
		},
	})
}

func TestUpstreamGo123PairedSelectTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/stmt0.go",
		topic:    "paired select receive store targets",
		goSetup: `
import "database/sql"
type Code byte
type Cell struct { Value Code; Open bool }
type Row struct { Flags [1]bool }
type Link struct { *Cell }
var queue <-chan Code
var raw <-chan byte
func cell() Cell { return Cell{} }
func link() Link { return Link{} }
func rows() [1]Cell { return [1]Cell{} }
func history() *sql.NullBool { return nil }
`,
		kmSetup: `
import go sql from "database/sql";
type Code=distinct byte;
struct Cell { public Value:Code; public Open:boolean; }
struct Row { public Flags:[1]boolean; }
struct Link { *Cell; }
const queue:GoReceiveChannel<Code>=nil;
const raw:GoReceiveChannel<byte>=nil;
function cell():Cell { return Cell{Value:0,Open:false}; }
function link():Link { return Link{Cell:nil}; }
function rows():[1]Cell { return [cell()]; }
function history():*sql.NullBool { return nil; }
`,
		cases: []upstreamGoTypeCase{
			{"fields of an addressable record", `c:=cell();select{case c.Value,c.Open=<-queue: default:}`, `let c=cell();select{case [c.Value,c.Open]=<-queue{} default{}}`, "", ""},
			{"indexed record field as status", `v:=[]Cell{cell()};select{case v[0].Value,v[0].Open=<-queue: default:}`, `const v=[cell()];select{case [v[0].Value,v[0].Open]=<-queue{} default{}}`, "", ""},
			{"status stored in an array field", `var row *Row;select{case _,row.Flags[0]=<-queue: default:}`, `const row:*Row=nil;select{case [_,row.Flags[0]]=<-queue{} default{}}`, "", ""},
			{"defined narrow map key", `m:=map[Code]bool{};select{case _,m[255]=<-queue: default:}`, `const m:Map<Code,boolean>={};select{case [_,m[255]]=<-queue{} default{}}`, "", ""},
			{"promoted field and dereference", `var v Code;select{case *(&v),link().Open=<-queue: default:}`, `let v=Code(0);select{case [*(&v),link().Open]=<-queue{} default{}}`, "", ""},
			{"imported Go field", `select{case _,history().Valid=<-queue: default:}`, `select{case [_,history().Valid]=<-queue{} default{}}`, "", ""},
			{"pointer to fixed array", `var target *[1]Cell;select{case target[0].Value,target[0].Open=<-queue: default:}`, `const target:*[1]Cell=nil;select{case [target[0].Value,target[0].Open]=<-queue{} default{}}`, "", ""},
			{"explicit indirect status", `var p *bool;select{case _,*p=<-queue: default:}`, `const p:*boolean=nil;select{case [_,*p]=<-queue{} default{}}`, "", ""},
			{"discard both results", `select{case _,_=<-queue: default:}`, `select{case [_,_]=<-queue{} default{}}`, "", ""},
			{"defined payload type retained in map slot", `v:=map[int]Code{};select{case v[0],_=<-queue: default:}`, `const v:Map<int,Code>={};select{case [v[0],_]=<-queue{} default{}}`, "", ""},
			{"non-addressable array result", `select{case _,rows()[0].Open=<-queue: default:} // want-error`, `select{case [_,rows()[0].Open]=<-queue{} default{}} // want-error`, "cannot assign", "not assignable"},
			{"non-addressable record field", `select{case _,cell().Open=<-queue: default:} // want-error`, `select{case [_,cell().Open]=<-queue{} default{}} // want-error`, "cannot assign", "not assignable"},
			{"non-addressable field of map copy", `v:=map[int]Cell{};select{case _,v[0].Open=<-queue: default:} // want-error`, `const v:Map<int,Cell>={};select{case [_,v[0].Open]=<-queue{} default{}} // want-error`, "cannot assign", "not assignable"},
			{"array status target out of bounds", `var row *Row;select{case _,row.Flags[1]=<-queue: default:} // want-error`, `const row:*Row=nil;select{case [_,row.Flags[1]]=<-queue{} default{}} // want-error`, "out of bounds", "out of bounds"},
			{"wrong payload field type", `c:=cell();select{case c.Value,c.Open=<-raw: default:} // want-error`, `let c=cell();select{case [c.Value,c.Open]=<-raw{} default{}} // want-error`, "cannot use", "cannot use"},
			{"wrong status field type", `c:=cell();select{case _,c.Value=<-queue: default:} // want-error`, `let c=cell();select{case [_,c.Value]=<-queue{} default{}} // want-error`, "bool", "boolean"},
			{"overflow in a status map key", `v:=map[Code]bool{};select{case _,v[256]=<-queue: default:} // want-error`, `const v:Map<Code,boolean>={};select{case [_,v[256]]=<-queue{} default{}} // want-error`, "overflows", "overflows"},
			{"constant payload target", `const v Code=1;select{case v,_=<-queue: default:} // want-error`, `const v:Code=1;select{case [v,_]=<-queue{} default{}} // want-error`, "cannot assign", "cannot assign to const"},
		},
	}})
}
