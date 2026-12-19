package compiler

import "testing"

func TestUpstreamGo123CheckedStatusTypeChecks(t *testing.T) {
	t.Parallel()
	runUpstreamGoTypeChecks(t, []upstreamGoTypeGroup{{
		upstream: "check/stmt0.go",
		topic:    "contextual boolean status of comma-ok operations",
		goSetup: `
type Flag bool
type Number int
type Alias = Flag
type Holder struct { Present Flag }
var values map[int]int
var queue <-chan int
var input any
func typed() (int,bool) { return 7,true }
func accept(bool) {}
func generic[T ~bool](mapValue map[int]int) (ok T) { _,ok=mapValue[0];return }
`,
		kmSetup: `
type Flag=distinct boolean;
type Number=distinct int;
alias Alias=Flag;
struct Holder { public Present:Flag; }
let values:Map<int,int>=nil;
let queue:GoReceiveChannel<int>=nil;
let input:interface{}=7;
function typed():(int,boolean){return 7,true;}
function accept(ok:boolean):void{}
constraint Flags=~boolean;
function generic<T extends Flags>(mapValue:Map<int,int>):T{let ok:T=false;[_,ok]=mapValue[0];return ok;}
`,
		cases: []upstreamGoTypeCase{
			{"lookup into defined boolean", `var ok Flag;_,ok=values[0];_=ok`, `let ok:Flag=false;[_,ok]=values[0];`, "", ""},
			{"receive into defined boolean", `var ok Flag;_,ok=<-queue;_=ok`, `let ok:Flag=false;[_,ok]=<-queue;`, "", ""},
			{"assertion into defined boolean", `var ok Flag;_,ok=input.(int);_=ok`, `let ok:Flag=false;[_,ok]=input as? int;`, "", ""},
			{"select assigns a defined boolean variable", `var ok Flag;select{case _,ok=<-queue: default:};_=ok`, `let ok:Flag=false;select{case [_,ok]=<-queue{} default{}}`, "", ""},
			{"select assigns a defined boolean field", `var dst Holder;select{case _,dst.Present=<-queue: default:}`, `let dst=Holder{Present:false};select{case [_,dst.Present]=<-queue{} default{}}`, "", ""},
			{"select assigns a defined boolean map slot", `dst:=map[int]Flag{};select{case _,dst[0]=<-queue: default:}`, `const dst:Map<int,Flag>={};select{case [_,dst[0]]=<-queue{} default{}}`, "", ""},
			{"lookup assigns a defined boolean through a pointer", `var flag Flag;p:=&flag;_,*p=values[0]`, `let flag:Flag=false;const p=&flag;[_,*p]=values[0];`, "", ""},
			{"assertion into a defined boolean alias", `var flag Alias;_,flag=input.(int);_=flag`, `let flag:Alias=false;[_,flag]=input as? int;`, "", ""},
			{"status can be boxed into any", `var flag any;_,flag=values[0];_=flag`, `let flag:interface{}=false;[_,flag]=values[0];`, "", ""},
			{"declarations default to bool", `_,a:=values[0];_,b:=<-queue;_,c:=input.(int);accept(a);accept(b);accept(c)`, `const [_,a]=values[0];const [_,b]=<-queue;const [_,c]=input as? int;accept(a);accept(b);accept(c);`, "", ""},
			{"select declarations default to bool", `select{case _,flag:=<-queue:accept(flag);default:}`, `select{case const [_,flag]=<-queue{accept(flag);} default{}}`, "", ""},
			{"status targets can be boolean type parameters", `var ok Flag=generic[Flag](values);_=ok`, `const ok:Flag=generic<Flag>(values);`, "", ""},
			{"ordinary bool return retains its type", `var ok Flag;_,ok=typed();_=ok // want-error`, `let ok:Flag=false;[_,ok]=typed(); // want-error`, "cannot use", "cannot use"},
			{"inferred lookup flag retains its default type", `_,status:=values[0];var flag Flag=status;_=flag // want-error`, `const [_,status]=values[0];const flag:Flag=status; // want-error`, "cannot use", "cannot use"},
			{"boolean status cannot be stored in a defined integer", `var flag Number;_,flag=values[0];_=flag // want-error`, `let flag:Number=0;[_,flag]=values[0]; // want-error`, "cannot use", "cannot use"},
			{"assertion flag cannot be stored in a string", `var flag string;_,flag=input.(int);_=flag // want-error`, `let flag:bstring=b"";[_,flag]=input as? int; // want-error`, "cannot use", "cannot use"},
			{"checked receive cannot overwrite a constant flag", `const flag Flag=false;_,flag=<-queue // want-error`, `const flag:Flag=false;[_,flag]=<-queue; // want-error`, "cannot assign", "cannot assign to const"},
			{"select status keeps scoped type restrictions", `var f *Flag;select{case _,f=<-queue: default:};_=f // want-error`, `let f:*Flag=nil;select{case [_,f]=<-queue{} default{}} // want-error`, "cannot use", "cannot use"},
		},
	}})
}
