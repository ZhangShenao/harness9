// Streaming helper for the Provider layer: a tool call accumulator shared across vendors.
//
// The streaming APIs of both OpenAI and Anthropic split the fields of one tool call over several chunks:
//
//	first chunk       — carries ID and Name (marks the start of the tool call)
//	following chunks  — carry fragments of the arguments JSON (input_json_delta / function.arguments)
//
// The consumer has to merge these deltas by Index into a complete schema.ToolCall. The two Providers used to keep
// their own identical accumulators (openaiToolCallAccumulator / anthropicToolCallAccumulator);
// this file holds the single shared implementation.
package provider

import (
	"sort"
	"strings"

	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// toolCallAccumulator buffers the fields of one tool call as they arrive in pieces during streaming.
// Arguments is built up with a strings.Builder to avoid repeated allocations.
type toolCallAccumulator struct {
	index int
	id    string
	name  string
	args  strings.Builder
}

// toolCallAccumulators is a set of accumulators keyed by Index, shared by the OpenAI and Anthropic streaming Providers.
// One stream can carry several parallel tool calls (Parallel Tool Calling), each kept apart by its Index.
type toolCallAccumulators map[int]*toolCallAccumulator

// newToolCallAccumulators creates an empty set of accumulators.
func newToolCallAccumulators() toolCallAccumulators {
	return make(toolCallAccumulators)
}

// get returns the accumulator for idx, creating it and adding it to the set if it does not exist.
func (a toolCallAccumulators) get(idx int) *toolCallAccumulator {
	if acc, ok := a[idx]; ok {
		return acc
	}
	acc := &toolCallAccumulator{index: idx}
	a[idx] = acc
	return acc
}

// start records ID and Name when a tool call first appears in the streamed response.
// A repeated call for the same idx overwrites the old values (should not happen: Providers call it only on *_start).
func (a toolCallAccumulators) start(idx int, id, name string) {
	acc := a.get(idx)
	acc.id = id
	acc.name = name
}

// appendArgs appends a fragment of the arguments JSON to the buffer of the accumulator for idx.
func (a toolCallAccumulators) appendArgs(idx int, partial string) {
	a.get(idx).args.WriteString(partial)
}

// finalize assembles the accumulated results into a ToolCall list in ascending Index order, carried by StreamChunkDone.
// A nil result means the stream had no tool calls (not an error).
//
// Important fix: collect the keys that actually exist and walk them in ascending order, instead of assuming that keys run from 0.
// In an Anthropic stream, index is the content block number: with extended thinking or text present,
// the thinking/text block takes index 0 and tool_use blocks start at 1, so the key set is {1,2,3}, not {0,1,2}.
// The old loop `for i:=0;i<len(a);i++` missed the last tool calls because a[0] did not exist,
// silently dropping tool calls that the model had made.
func (a toolCallAccumulators) finalize() []schema.ToolCall {
	if len(a) == 0 {
		return nil
	}
	keys := make([]int, 0, len(a))
	for k := range a {
		keys = append(keys, k)
	}
	sort.Ints(keys)

	result := make([]schema.ToolCall, 0, len(a))
	for _, k := range keys {
		acc := a[k]
		result = append(result, schema.ToolCall{
			ID:        acc.id,
			Name:      acc.name,
			Arguments: []byte(acc.args.String()),
		})
	}
	return result
}
