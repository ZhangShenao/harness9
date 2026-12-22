// Package harness9 runs a tool-calling agent inside a Go application.
//
// Create an [Agent] with [New] and a [Provider]. Use [Agent.Run] for a final
// answer with usage and event history, or [Agent.RunStream] to handle events
// as they arrive. Pass prior user and assistant messages to continue a chat.
//
// An agent starts without tools. Use [WithTools] to expose specific functions.
// [WithDefaultTools] enables local file access, shell execution and web requests.
// The host application is responsible for isolation and tool authorization.
//
// For runnable examples without API credentials, see examples/tool-failure,
// examples/cancellation and examples/concurrent-sessions in the repository.
package harness9

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"go.opentelemetry.io/otel/trace"

	"github.com/ZhangShenao/harness9/v2/internal/agentengine"
	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
	"github.com/ZhangShenao/harness9/v2/internal/hooks"
	"github.com/ZhangShenao/harness9/v2/internal/modelprovider"
	"github.com/ZhangShenao/harness9/v2/internal/observability"
	"github.com/ZhangShenao/harness9/v2/internal/provider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
	"github.com/ZhangShenao/harness9/v2/internal/tools"
)

// Role identifies the speaker role of a conversation message.
type Role = schema.Role

const (
	// RoleSystem defines instructions and constraints for the agent.
	RoleSystem Role = schema.RoleSystem
	// RoleUser represents user prompts and tool execution observations.
	RoleUser Role = schema.RoleUser
	// RoleAssistant represents model responses and tool call requests.
	RoleAssistant Role = schema.RoleAssistant
)

// Message is the core unit of multi-turn conversation state.
type Message = schema.Message

// ToolDefinition describes a tool's name, purpose, and JSON Schema parameters.
type ToolDefinition = schema.ToolDefinition

// ToolCall represents a single tool invocation requested by the model.
type ToolCall = schema.ToolCall

// ToolResult holds the execution output of a single tool invocation.
type ToolResult = schema.ToolResult

// Usage records token consumption returned by an LLM provider.
type Usage = schema.Usage

// EventType enumerates all standard events emitted by the Agent runtime.
type EventType = agentevent.Type

const (
	// EventTaskStarted is emitted once when a run begins.
	EventTaskStarted EventType = agentevent.TaskStarted
	// EventTextDelta streams incremental assistant content or reasoning text.
	EventTextDelta EventType = agentevent.TextDelta
	// EventToolStarted is emitted right before a tool begins executing.
	EventToolStarted EventType = agentevent.ToolStarted
	// EventToolCompleted is emitted after a tool finishes (success or error).
	EventToolCompleted EventType = agentevent.ToolCompleted
	// EventModelFinished is emitted when a single model turn completes.
	EventModelFinished EventType = agentevent.ModelFinished
	// EventModelUsage reports token consumption for a model turn.
	EventModelUsage EventType = agentevent.ModelUsage
	// EventRunCompleted is the terminal event for a successful run.
	EventRunCompleted EventType = agentevent.RunCompleted
	// EventRunFailed is the terminal event for a failed run.
	EventRunFailed EventType = agentevent.RunFailed
	// EventRunCancelled is the terminal event for a cancelled run.
	EventRunCancelled EventType = agentevent.RunCancelled
)

// TextKind distinguishes regular assistant content from reasoning deltas.
type TextKind = agentevent.TextKind

const (
	// TextKindContent marks normal assistant response text.
	TextKindContent TextKind = agentevent.TextKindContent
	// TextKindThinking marks reasoning or extended-thinking text.
	TextKindThinking TextKind = agentevent.TextKindThinking
)

// Event is the typed event envelope emitted during Agent.RunStream.
type Event = agentevent.Event

// TextDeltaData is the payload of EventTextDelta.
type TextDeltaData = agentevent.TextDeltaData

// ToolStartedData is the payload of EventToolStarted.
type ToolStartedData = agentevent.ToolStartedData

// ToolCompletedData is the payload of EventToolCompleted.
type ToolCompletedData = agentevent.ToolCompletedData

// ModelUsageData is the payload of EventModelUsage.
type ModelUsageData = agentevent.ModelUsageData

// RunCompletedData is the payload of EventRunCompleted.
type RunCompletedData = agentevent.RunCompletedData

// RunFailedData is the payload of EventRunFailed.
type RunFailedData = agentevent.RunFailedData

// RunCancelledData is the payload of EventRunCancelled.
type RunCancelledData = agentevent.RunCancelledData

// Provider is the minimal LLM backend contract for the public SDK.
// Implementations only need to provide Generate; built-in providers created
// via NewProviderFromEnv, NewOpenAIProvider, and NewAnthropicProvider also
// stream token deltas automatically.
type Provider interface {
	// Generate sends the conversation and the available tools to the model and
	// returns its response message plus token usage. Usage may be nil when the
	// backend does not report it.
	Generate(ctx context.Context, messages []Message, availableTools []ToolDefinition) (*Message, *Usage, error)
}

// Tool is the contract for custom or built-in tools callable by an Agent.
type Tool interface {
	// Name returns the unique identifier the model uses to call this tool.
	Name() string
	// Definition describes the tool to the model: name, purpose and JSON Schema
	// parameters.
	Definition() ToolDefinition
	// Execute runs the tool with raw JSON arguments and returns its textual
	// output. A non-nil error is reported to the model as a failed observation.
	Execute(ctx context.Context, args json.RawMessage) (string, error)
}

// ToolAction is the pre-execution verdict returned by a [Hook].
type ToolAction string

const (
	// ToolActionAllow lets the tool call proceed. An empty action is treated as
	// ToolActionAllow so the zero value of [ToolDecision] is permissive.
	ToolActionAllow ToolAction = "allow"
	// ToolActionDeny blocks the tool call. The model receives [ToolDecision.Reason]
	// as an error observation and can adapt on the next turn.
	ToolActionDeny ToolAction = "deny"
)

// ToolDecision is the structured verdict a [Hook] returns from BeforeTool.
type ToolDecision struct {
	// Action decides whether the tool runs. Unknown values are treated as a deny.
	Action ToolAction
	// Reason explains a deny to the model and is surfaced as the tool observation.
	Reason string
	// ModifiedArgs optionally replaces the tool arguments before execution.
	ModifiedArgs json.RawMessage
}

// AllowTool returns a decision that lets the tool call proceed.
func AllowTool() ToolDecision { return ToolDecision{Action: ToolActionAllow} }

// DenyTool returns a decision that blocks the tool call with reason.
func DenyTool(reason string) ToolDecision {
	return ToolDecision{Action: ToolActionDeny, Reason: reason}
}

// Hook intercepts tool execution inside an [Agent]. Register hooks with
// [WithHooks]. Hooks run in registration order before the tool and in reverse
// order after it, so they compose like nested middleware.
//
// Both methods may be called concurrently from multiple goroutines when the
// model requests several tool calls in one turn; implementations must be safe
// for concurrent use.
type Hook interface {
	// BeforeTool runs before a tool executes and decides whether it proceeds.
	// Returning an error blocks the call and reports the error to the model.
	BeforeTool(ctx context.Context, call ToolCall) (ToolDecision, error)
	// AfterTool runs after a tool executes and may rewrite the result, for
	// example to redact secrets or truncate large output.
	AfterTool(ctx context.Context, call ToolCall, result ToolResult) ToolResult
}

// hookAdapter bridges the public Hook contract to the internal tool hook chain.
type hookAdapter struct {
	hook Hook
}

func (a hookAdapter) BeforeExecute(ctx context.Context, call ToolCall) (context.Context, hooks.HookDecision, error) {
	dec, err := a.hook.BeforeTool(ctx, call)
	if err != nil {
		return ctx, hooks.HookDecision{}, err
	}
	switch dec.Action {
	case ToolActionAllow, "":
		return ctx, hooks.HookDecision{Action: hooks.HookActionAllow, ModifiedArgs: dec.ModifiedArgs}, nil
	case ToolActionDeny:
		return ctx, hooks.HookDecision{Action: hooks.HookActionDeny, Reason: dec.Reason, ModifiedArgs: dec.ModifiedArgs}, nil
	default:
		reason := dec.Reason
		if reason == "" {
			reason = fmt.Sprintf("hook returned unknown action %q", dec.Action)
		}
		return ctx, hooks.HookDecision{Action: hooks.HookActionDeny, Reason: reason}, nil
	}
}

func (a hookAdapter) AfterExecute(ctx context.Context, call ToolCall, result ToolResult) ToolResult {
	return a.hook.AfterTool(ctx, call, result)
}

// funcTool adapts a plain Go function to the Tool interface.
type funcTool struct {
	def ToolDefinition
	fn  func(ctx context.Context, args json.RawMessage) (string, error)
}

func (f *funcTool) Name() string               { return f.def.Name }
func (f *funcTool) Definition() ToolDefinition { return f.def }
func (f *funcTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	return f.fn(ctx, args)
}

// NewFuncTool creates a Tool from a Go function and JSON Schema parameter spec.
// If inputSchema is nil or empty, an empty JSON object schema is used.
func NewFuncTool(
	name string,
	description string,
	inputSchema json.RawMessage,
	fn func(ctx context.Context, args json.RawMessage) (string, error),
) Tool {
	var parsed any = map[string]any{
		"type":       "object",
		"properties": map[string]any{},
	}
	if len(inputSchema) > 0 {
		var m map[string]any
		if err := json.Unmarshal(inputSchema, &m); err == nil && m != nil {
			parsed = m
		}
	}
	return &funcTool{
		def: ToolDefinition{
			Name:        name,
			Description: description,
			InputSchema: parsed,
		},
		fn: fn,
	}
}

// DefaultTools returns the built-in toolset. Only file tools enforce the workDir boundary.
// The set includes read_file, write_file, edit_file, bash, web_fetch, and web_search.
func DefaultTools(workDir string) []Tool {
	return []Tool{
		tools.NewReadFileTool(workDir),
		tools.NewWriteFileTool(workDir),
		tools.NewEditFileTool(workDir),
		tools.NewBashTool(workDir),
		tools.NewWebFetchTool(),
		tools.NewWebSearchTool(),
	}
}

// NewProviderFromEnv creates an OpenAI-compatible provider selected from
// environment variables (LLM_PROVIDER and provider-specific credentials).
// An empty model selects the provider default. To use LLM_MODEL, pass its
// value explicitly. For the Anthropic Messages API use [NewAnthropicProvider].
func NewProviderFromEnv(model string) (Provider, error) {
	if model == "" {
		model = provider.DefaultModelFromEnv()
	}
	return provider.NewFromEnv(model)
}

// NewOpenAIProvider creates an OpenAI-compatible provider configured via
// OPENAI_API_KEY and OPENAI_BASE_URL.
func NewOpenAIProvider(model string) (Provider, error) {
	return provider.NewOpenAIProvider(model)
}

// NewAnthropicProvider creates an Anthropic Messages API provider configured
// via ANTHROPIC_API_KEY and ANTHROPIC_BASE_URL.
func NewAnthropicProvider(model string, maxTokens int64) (Provider, error) {
	return provider.NewAnthropicProvider(model, maxTokens)
}

// Option configures an Agent created with New.
type Option func(*agentConfig)

type agentConfig struct {
	model              string
	workDir            string
	systemPrompt       string
	tools              []Tool
	maxTurns           int
	toolTimeout        time.Duration
	maxConcurrentTools int
	contextWindow      int
	hooks              []Hook
	observer           agentengine.Observer
}

// WithModel sets the display model name attached to task.started events.
func WithModel(model string) Option {
	return func(c *agentConfig) { c.model = model }
}

// WithWorkDir sets the agent's working directory for system prompts and events.
func WithWorkDir(dir string) Option {
	return func(c *agentConfig) { c.workDir = dir }
}

// WithSystemPrompt overrides the default system prompt.
func WithSystemPrompt(prompt string) Option {
	return func(c *agentConfig) { c.systemPrompt = prompt }
}

// WithTools registers one or more tools with the agent.
func WithTools(ts ...Tool) Option {
	return func(c *agentConfig) { c.tools = append(c.tools, ts...) }
}

// WithDefaultTools registers the built-in filesystem, bash, and web tools
// with workDir as the file root and shell working directory. This does not sandbox bash.
func WithDefaultTools(workDir string) Option {
	return func(c *agentConfig) {
		c.tools = append(c.tools, DefaultTools(workDir)...)
	}
}

// WithMaxTurns sets the maximum ReAct turns per run (default 50).
func WithMaxTurns(n int) Option {
	return func(c *agentConfig) { c.maxTurns = n }
}

// WithToolTimeout sets the per-tool execution timeout.
func WithToolTimeout(d time.Duration) Option {
	return func(c *agentConfig) { c.toolTimeout = d }
}

// WithMaxConcurrentTools sets the maximum concurrent tool calls per turn (default 4).
func WithMaxConcurrentTools(n int) Option {
	return func(c *agentConfig) { c.maxConcurrentTools = n }
}

// WithContextWindow sets the context window size reported in EventModelUsage.
func WithContextWindow(tokens int) Option {
	return func(c *agentConfig) { c.contextWindow = tokens }
}

// WithHooks registers tool execution hooks. Hooks run in the order given
// before each tool call and in reverse order afterwards. A hook that denies a
// call prevents the tool from running and returns its reason to the model as an
// error observation.
func WithHooks(hs ...Hook) Option {
	return func(c *agentConfig) { c.hooks = append(c.hooks, hs...) }
}

// WithTelemetry configures OpenTelemetry tracing for the agent.
//
// TracerProvider receives the spans the agent emits for each run and turn
// (harness9.interaction -> harness9.turn). Pass nil to disable telemetry:
// the default noop observer adds no spans and no overhead.
//
// Spans carry session.id, agent.turn and turn.has_tool_calls attributes. Use
// the same TracerProvider in the host application's exporter pipeline:
//
//	tp := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter))
//	agent, err := harness9.New(p, harness9.WithTelemetry(tp))
//
// The harness9.llm_request span around each model call is emitted by the engine
// observer this option installs (OnModelStart / OnModelEnd), not by the provider
// constructors ([NewProviderFromEnv], [NewOpenAIProvider], [NewAnthropicProvider]):
// they return the plain provider.
func WithTelemetry(tp trace.TracerProvider) Option {
	return func(c *agentConfig) {
		if tp == nil {
			c.observer = nil
			return
		}
		c.observer = observability.NewOTELEngineObserverFromTracer(tp.Tracer(observability.TracerName))
	}
}

// RunResult summarizes a completed blocking Agent.Run invocation.
type RunResult struct {
	// Output is the assistant's final text response.
	Output string
	// Turns is the number of LLM turns executed.
	Turns int
	// Usage aggregates token consumption across all turns.
	Usage Usage
	// Events contains every AgentEvent emitted during the run in order.
	Events []Event
}

// Agent embeds the event-driven harness9 ReAct loop for Go applications.
type Agent struct {
	engine *agentengine.Engine
	model  string
}

// New constructs an Agent backed by the given Provider and options.
func New(p Provider, opts ...Option) (*Agent, error) {
	if p == nil {
		return nil, errors.New("harness9: provider must not be nil")
	}

	cfg := agentConfig{
		maxTurns:           50,
		maxConcurrentTools: 4,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	registry := tools.NewRegistry()
	for _, t := range cfg.tools {
		if t == nil {
			return nil, errors.New("harness9: tool must not be nil")
		}
		if t.Name() == "" {
			return nil, errors.New("harness9: tool name must not be empty")
		}
		if err := registry.Register(t); err != nil {
			return nil, fmt.Errorf("harness9: register tool %q: %w", t.Name(), err)
		}
	}

	mp := toModelProvider(p)
	eng := agentengine.New(mp, withHooks(registry, cfg.hooks), agentengine.Config{
		Model:              cfg.model,
		WorkDir:            cfg.workDir,
		SystemPrompt:       cfg.systemPrompt,
		MaxTurns:           cfg.maxTurns,
		ToolTimeout:        cfg.toolTimeout,
		MaxConcurrentTools: cfg.maxConcurrentTools,
		ContextWindow:      cfg.contextWindow,
		Observer:           cfg.observer,
	})
	return &Agent{engine: eng, model: cfg.model}, nil
}

// Run executes the agent loop synchronously and returns the aggregated RunResult.
func (a *Agent) Run(ctx context.Context, prompt string, history ...Message) (*RunResult, error) {
	var (
		mu  sync.Mutex
		res RunResult
	)

	err := a.RunStream(ctx, prompt, func(ev Event) {
		mu.Lock()
		defer mu.Unlock()
		res.Events = append(res.Events, ev)
		switch ev.Type {
		case EventModelUsage:
			if d, ok := ev.Data.(ModelUsageData); ok {
				res.Usage.InputTokens += d.InputTokens
				res.Usage.OutputTokens += d.OutputTokens
			}
		case EventRunCompleted:
			if d, ok := ev.Data.(RunCompletedData); ok {
				res.Output = d.Output
				res.Turns = d.Turns
			}
		}
	}, history...)

	return &res, err
}

// RunStream executes the agent loop and delivers standard AgentEvents to emit.
// emit must be safe for concurrent calls when multiple tools execute in parallel.
func (a *Agent) RunStream(ctx context.Context, prompt string, emit func(Event), history ...Message) error {
	runID := fmt.Sprintf("sdk_%d", time.Now().UTC().UnixNano())
	return a.engine.Run(ctx, agentengine.Request{
		RunID:   runID,
		Prompt:  prompt,
		History: history,
		Model:   a.model,
	}, emit)
}

// withHooks wraps registry in the internal hook chain when public hooks are
// configured. With no hooks the registry is returned unchanged, so the default
// execution path keeps no extra indirection.
func withHooks(registry tools.Registry, hs []Hook) tools.Registry {
	if len(hs) == 0 {
		return registry
	}
	adapted := make([]hooks.ToolHook, 0, len(hs))
	for _, h := range hs {
		if h == nil {
			continue
		}
		adapted = append(adapted, hookAdapter{hook: h})
	}
	if len(adapted) == 0 {
		return registry
	}
	return hooks.NewHookRegistry(registry, adapted...)
}

// toModelProvider adapts either a full streaming internal LLMProvider or a
// minimal blocking public Provider into modelprovider.Provider.
func toModelProvider(p Provider) modelprovider.Provider {
	if full, ok := p.(provider.LLMProvider); ok {
		return modelprovider.New(full)
	}
	return modelprovider.New(&blockingProviderAdapter{inner: p})
}

type blockingProviderAdapter struct {
	inner Provider
}

func (b *blockingProviderAdapter) Generate(
	ctx context.Context,
	messages []schema.Message,
	availableTools []schema.ToolDefinition,
) (*schema.Message, *schema.Usage, error) {
	return b.inner.Generate(ctx, messages, availableTools)
}

func (b *blockingProviderAdapter) GenerateStream(
	ctx context.Context,
	messages []schema.Message,
	availableTools []schema.ToolDefinition,
) (<-chan schema.StreamChunk, error) {
	msg, usage, err := b.inner.Generate(ctx, messages, availableTools)
	if err != nil {
		return nil, err
	}
	ch := make(chan schema.StreamChunk, 2)
	if msg != nil && msg.Content != "" && len(msg.ToolCalls) == 0 {
		ch <- schema.StreamChunk{
			Type:  schema.StreamChunkTextDelta,
			Delta: msg.Content,
		}
	}
	ch <- schema.StreamChunk{
		Type:    schema.StreamChunkDone,
		Message: msg,
		Usage:   usage,
	}
	close(ch)
	return ch, nil
}
