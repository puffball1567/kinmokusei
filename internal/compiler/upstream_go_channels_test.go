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
	})
}
