// Package agentengine 实现事件驱动的 Agent Loop。
//
// 与旧引擎（internal/engine）的区别：
//   - 只依赖标准 ModelProvider（internal/modelprovider）与 Toolbox，
//     不直接依赖任何厂商 SDK；
//   - 循环的每一次状态变化都产生标准 AgentEvent（internal/agentevent），
//     传输层直接把这些事件写入 SSE，不需要再做一次事件翻译；
//   - 一次 Run 恰好产生一个终止事件（run.completed / run.failed /
//     run.cancelled），调用方无需猜测任务是否结束。
//
// Agent Loop 本身是事件驱动的状态推进：
//
//	task.started
//	┌─ model stream ── text.delta* ── model.finished ── model.usage?
//	│                                        │
//	│                              有工具调用？
//	│                              ├─ 是 → tool.started* → tool.completed* → 下一 Turn
//	│                              └─ 否 → run.completed
//	└─ 取消 → run.cancelled / 异常 → run.failed
package agentengine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ZhangShenao/harness9/v2/internal/agentevent"
	"github.com/ZhangShenao/harness9/v2/internal/modelprovider"
	"github.com/ZhangShenao/harness9/v2/internal/schema"
)

// Toolbox 是 AgentEngine 对工具系统的全部依赖。
// tools.Registry 隐式满足该接口。
type Toolbox interface {
	GetAvailableTools() []schema.ToolDefinition
	Execute(ctx context.Context, call schema.ToolCall) schema.ToolResult
}

// EmitFunc 接收引擎产生的标准事件。实现必须并发安全：
// 并发执行的工具会在各自 goroutine 中上报 tool.completed。
type EmitFunc func(agentevent.Event)

// Observer 观察一次 Run 的生命周期，供可观测层（OpenTelemetry 等）无侵入接入。
//
// 每个方法都接收并返回 context.Context：实现可以把 Span 或其他值注入 ctx，
// 引擎会把 OnInteractionStart / OnTurnStart 返回的 ctx 继续传给 LLM 调用与
// 工具执行，从而形成正确的父子 Span 关系。
//
// 接口定义在消费方（本包），observability.OTELEngineObserver 通过结构化类型
// 直接满足它，无需本包依赖任何 OTEL 库。
type Observer interface {
	// OnInteractionStart 在 Run 入口调用，返回增强后的 ctx。
	OnInteractionStart(ctx context.Context, runID, prompt string) context.Context
	// OnInteractionEnd 在 Run 退出时调用（defer 保证执行）。turns 是实际执行的轮数。
	OnInteractionEnd(ctx context.Context, turns int, err error)
	// OnTurnStart 在每个 Turn 开始时调用，返回本 Turn 的增强 ctx。
	OnTurnStart(ctx context.Context, turn int) context.Context
	// OnTurnEnd 在每个 Turn 结束时调用（工具执行完毕后）。
	OnTurnEnd(ctx context.Context, turn int, hasToolCalls bool)
	// OnModelStart 在调用模型前执行，返回本次模型调用的增强 ctx。
	OnModelStart(ctx context.Context, model string) context.Context
	// OnModelEnd 在模型调用结束后执行（成功或失败）。
	OnModelEnd(ctx context.Context, err error)
	// OnToolStart 在单个工具执行前调用，返回该工具执行的增强 ctx。
	// 同一 Turn 内并发执行的工具各自持有独立的 ctx，实现必须并发安全。
	OnToolStart(ctx context.Context, toolName string) context.Context
	// OnToolEnd 在单个工具执行后调用（成功或失败）。
	OnToolEnd(ctx context.Context, toolName string, isError bool)
}

// Request 是一次 Run 的输入。
type Request struct {
	// RunID 由 runs.Manager 分配，引擎只做透传（写入事件信封由 Manager 完成）。
	RunID string
	// Prompt 是本次用户输入。
	Prompt string
	// History 是此前的纯文本对话（user / assistant），用于多轮上下文。
	History []schema.Message
	// Model 是本次使用的模型名，仅用于 task.started 展示与日志。
	Model string
}

// Config 是 Engine 的构造配置。
type Config struct {
	// Model 是默认模型名（Request.Model 为空时使用）。
	Model string
	// WorkDir 是 Agent 的工作目录，写入 system prompt 与 task.started。
	WorkDir string
	// SystemPrompt 覆盖默认 system prompt；为空时使用 DefaultSystemPrompt。
	SystemPrompt string
	// MaxTurns 是单次 Run 的最大 Turn 数；<=0 时默认 50。
	MaxTurns int
	// ToolTimeout 是单个工具的执行超时；<=0 时不额外限制。
	ToolTimeout time.Duration
	// MaxConcurrentTools 是同一 Turn 内最大并发工具数；<=0 时默认 4。
	MaxConcurrentTools int
	// ContextWindow 是模型上下文窗口，仅用于 model.usage 展示。
	ContextWindow int
	// Observer 观察 Run 的生命周期（Span 注入等）；nil 时为 noop，零开销。
	Observer Observer
}

// noopObserver 是 Observer 的空实现，所有方法为零开销。
type noopObserver struct{}

func (noopObserver) OnInteractionStart(ctx context.Context, _, _ string) context.Context {
	return ctx
}
func (noopObserver) OnInteractionEnd(_ context.Context, _ int, _ error)     {}
func (noopObserver) OnTurnStart(ctx context.Context, _ int) context.Context { return ctx }
func (noopObserver) OnTurnEnd(_ context.Context, _ int, _ bool)             {}
func (noopObserver) OnModelStart(ctx context.Context, _ string) context.Context {
	return ctx
}
func (noopObserver) OnModelEnd(_ context.Context, _ error)                     {}
func (noopObserver) OnToolStart(ctx context.Context, _ string) context.Context { return ctx }
func (noopObserver) OnToolEnd(_ context.Context, _ string, _ bool)             {}

// Engine 是事件驱动的 Agent Loop 实现。
type Engine struct {
	provider modelprovider.Provider
	toolbox  Toolbox
	cfg      Config
}

// New 创建 AgentEngine。
func New(p modelprovider.Provider, toolbox Toolbox, cfg Config) *Engine {
	if cfg.MaxTurns <= 0 {
		cfg.MaxTurns = 50
	}
	if cfg.MaxConcurrentTools <= 0 {
		cfg.MaxConcurrentTools = 4
	}
	return &Engine{provider: p, toolbox: toolbox, cfg: cfg}
}

// Run 执行一次完整的 Agent Loop，并把标准事件推送给 emit。
//
// 终止语义：
//   - 正常收敛：发出 run.completed，返回 nil
//   - 用户取消：发出 run.cancelled，返回 context.Canceled
//   - 模型/协议/轮数错误：发出 run.failed，返回对应 error
//
// 无论走哪条路径，都保证恰好发出一个终止事件。
func (e *Engine) Run(ctx context.Context, req Request, emit EmitFunc) (err error) {
	if emit == nil {
		emit = func(agentevent.Event) {}
	}
	// 统一补齐事件信封字段：引擎层就知道 run_id，管理器入库时再分配 seq_id。
	// 这样直接消费 Engine 的调用方（测试、嵌入式使用）也能拿到完整事件。
	rawEmit := emit
	emit = func(ev agentevent.Event) {
		if ev.RunID == "" {
			ev.RunID = req.RunID
		}
		if ev.Timestamp.IsZero() {
			ev.Timestamp = time.Now().UTC()
		}
		rawEmit(ev)
	}
	start := time.Now()
	turns := 0
	finished := false

	finish := func(typ agentevent.Type, data any) {
		if finished {
			return
		}
		finished = true
		emit(agentevent.Event{Type: typ, Turn: turns, Data: data})
	}
	cancelled := func(reason string) {
		finish(agentevent.RunCancelled, agentevent.RunCancelledData{
			Reason:     reason,
			Turns:      turns,
			DurationMs: time.Since(start).Milliseconds(),
		})
	}
	failed := func(code, message string) {
		finish(agentevent.RunFailed, agentevent.RunFailedData{
			Code:       code,
			Message:    message,
			Turns:      turns,
			DurationMs: time.Since(start).Milliseconds(),
		})
	}

	// 可观测层接入：Observer 为 nil 时使用 noop，零开销。
	// OnInteractionEnd 的 defer 必须在 recover defer 之前注册（LIFO：recover 先执行，
	// 保证 Span 收尾时已拿到最终的 err）。
	obs := e.cfg.Observer
	if obs == nil {
		obs = noopObserver{}
	}
	ctx = obs.OnInteractionStart(ctx, req.RunID, req.Prompt)
	defer func() { obs.OnInteractionEnd(ctx, turns, err) }()

	// 兜底：任何未被显式处理的退出路径（含 panic）都必须产生终止事件，
	// 否则 SSE 订阅者会永远等待，前端无法判断任务已经结束。
	defer func() {
		if rec := recover(); rec != nil {
			failed("panic", fmt.Sprintf("Agent 引擎发生 panic：%v", rec))
			err = fmt.Errorf("agentengine: panic: %v", rec)
			return
		}
		if finished {
			return
		}
		if ctx.Err() != nil {
			cancelled("任务已取消")
			err = ctx.Err()
			return
		}
		failed("internal_error", "Agent 引擎在发出终止事件前退出")
		err = errors.New("agentengine: 引擎未产生终止事件")
	}()

	if e.provider == nil {
		failed("provider_unavailable", "没有可用的 ModelProvider")
		return errors.New("agentengine: 没有可用的 ModelProvider")
	}

	model := req.Model
	if model == "" {
		model = e.cfg.Model
	}
	systemPrompt := e.cfg.SystemPrompt
	if systemPrompt == "" {
		systemPrompt = DefaultSystemPrompt(e.cfg.WorkDir, model)
	}

	var toolDefs []schema.ToolDefinition
	if e.toolbox != nil {
		toolDefs = e.toolbox.GetAvailableTools()
	}
	emit(agentevent.Event{
		Type: agentevent.TaskStarted,
		Data: agentevent.TaskStartedData{
			Prompt:    req.Prompt,
			Model:     model,
			WorkDir:   e.cfg.WorkDir,
			ToolCount: len(toolDefs),
		},
	})

	messages := buildMessages(systemPrompt, req.History, req.Prompt)
	var finalOutput string

	for {
		if ctx.Err() != nil {
			cancelled("任务已取消")
			return ctx.Err()
		}
		turns++
		if turns > e.cfg.MaxTurns {
			failed("max_turns_exceeded", fmt.Sprintf("超过最大 Turn 数（%d）", e.cfg.MaxTurns))
			return fmt.Errorf("agentengine: 超过最大 Turn 数（%d）", e.cfg.MaxTurns)
		}

		// Turn Span：所有退出路径都必须配平 OnTurnEnd，否则 Span 泄漏。
		turnCtx := obs.OnTurnStart(ctx, turns)
		turnEnded := false
		endTurn := func(hasToolCalls bool) {
			if turnEnded {
				return
			}
			turnEnded = true
			obs.OnTurnEnd(turnCtx, turns, hasToolCalls)
		}

		// Model Span：包裹本次模型调用，错误路径也要配平 OnModelEnd。
		modelCtx := obs.OnModelStart(turnCtx, model)
		message, usage, streamErr := e.streamTurn(modelCtx, turns, messages, toolDefs, emit)
		obs.OnModelEnd(modelCtx, streamErr)
		if ctx.Err() != nil {
			endTurn(false)
			cancelled("任务已取消")
			return ctx.Err()
		}
		if streamErr != nil {
			endTurn(false)
			failed("model_error", streamErr.Error())
			return streamErr
		}
		if message == nil {
			endTurn(false)
			failed("empty_model_response", "模型返回了空响应")
			return errors.New("agentengine: 模型返回了空响应")
		}

		emit(agentevent.Event{
			Turn: turns,
			Type: agentevent.ModelFinished,
			Data: agentevent.ModelFinishedData{
				Turn:          turns,
				HasToolCalls:  len(message.ToolCalls) > 0,
				ToolCallCount: len(message.ToolCalls),
				ContentChars:  utf8.RuneCountInString(message.Content),
			},
		})
		if usage != nil {
			emit(agentevent.Event{
				Turn: turns,
				Type: agentevent.ModelUsage,
				Data: agentevent.ModelUsageData{
					Turn:          turns,
					InputTokens:   usage.InputTokens,
					OutputTokens:  usage.OutputTokens,
					TotalTokens:   usage.InputTokens + usage.OutputTokens,
					ContextWindow: e.cfg.ContextWindow,
				},
			})
		}

		messages = append(messages, *message)
		if message.Content != "" {
			finalOutput = message.Content
		}

		// 自然收敛：模型不再调用工具。
		if len(message.ToolCalls) == 0 {
			endTurn(false)
			finish(agentevent.RunCompleted, agentevent.RunCompletedData{
				Turns:      turns,
				DurationMs: time.Since(start).Milliseconds(),
				Output:     finalOutput,
			})
			return nil
		}

		results := e.executeTools(turnCtx, turns, message.ToolCalls, emit, obs)
		endTurn(true)
		if ctx.Err() != nil {
			cancelled("任务已取消")
			return ctx.Err()
		}
		for idx, tc := range message.ToolCalls {
			result := results[idx]
			messages = append(messages, schema.Message{
				Role:       schema.RoleUser,
				ToolCallID: tc.ID,
				Content:    result.Output,
				IsError:    result.IsError,
			})
		}
	}
}

// streamTurn 消费一次标准化模型流，把文本增量转换为 text.delta，
// 并返回完整的 assistant Message 与 usage。
func (e *Engine) streamTurn(
	ctx context.Context,
	turn int,
	messages []schema.Message,
	toolDefs []schema.ToolDefinition,
	emit EmitFunc,
) (*schema.Message, *schema.Usage, error) {
	stream, err := e.provider.Stream(ctx, messages, toolDefs)
	if err != nil {
		return nil, nil, fmt.Errorf("modelprovider: %w", err)
	}
	if stream == nil {
		return nil, nil, errors.New("modelprovider: 返回了 nil 事件流")
	}

	var content, thinking strings.Builder
	var message *schema.Message
	var usage *schema.Usage
	var streamErr error

	for ev := range stream {
		switch ev.Type {
		case modelprovider.EventTextDelta:
			if ev.Text == "" {
				continue
			}
			content.WriteString(ev.Text)
			emit(agentevent.Event{
				Turn: turn,
				Type: agentevent.TextDelta,
				Data: agentevent.TextDeltaData{Text: ev.Text, Kind: agentevent.TextKindContent},
			})
		case modelprovider.EventThinkingDelta:
			if ev.Text == "" {
				continue
			}
			thinking.WriteString(ev.Text)
			emit(agentevent.Event{
				Turn: turn,
				Type: agentevent.TextDelta,
				Data: agentevent.TextDeltaData{Text: ev.Text, Kind: agentevent.TextKindThinking},
			})
		case modelprovider.EventFinished:
			message = ev.Message
			usage = ev.Usage
		case modelprovider.EventError:
			streamErr = ev.Err
			if streamErr == nil {
				streamErr = errors.New("模型流返回了未知错误")
			}
		}
		if streamErr != nil {
			break
		}
	}

	if streamErr != nil {
		return nil, nil, streamErr
	}
	if message == nil {
		// 部分 Provider 不返回完整 Message，只靠增量；只要收到正文就补齐。
		if content.Len() == 0 && thinking.Len() == 0 {
			return nil, nil, nil
		}
		message = &schema.Message{Role: schema.RoleAssistant}
	}
	if message.Content == "" && content.Len() > 0 {
		message.Content = content.String()
	}
	// 推理内容不进入 assistant 正文历史，避免重复注入下一轮上下文；
	// 它只作为 text.delta(kind=thinking) 供前端展示。
	return message, usage, nil
}

// toolOutcome 是并发工具执行的内部结果。
type toolOutcome struct {
	index    int
	call     schema.ToolCall
	result   schema.ToolResult
	duration time.Duration
}

// executeTools 并发执行同一 Turn 内的所有工具调用，按完成顺序发送
// tool.completed，但按原始顺序返回结果以保持 Observation 与 ToolCall 对齐。
// obs 负责工具级 Span；未接入可观测层时传入 noopObserver，零开销。
func (e *Engine) executeTools(ctx context.Context, turn int, calls []schema.ToolCall, emit EmitFunc, obs Observer) []schema.ToolResult {
	results := make([]schema.ToolResult, len(calls))
	if len(calls) == 0 {
		return results
	}

	outcomes := make(chan toolOutcome, len(calls))
	sem := make(chan struct{}, e.cfg.MaxConcurrentTools)
	var wg sync.WaitGroup

	for idx, call := range calls {
		// 先发 tool.started，确保前端先看到卡片再收到结果。
		emit(agentevent.Event{
			Turn: turn,
			Type: agentevent.ToolStarted,
			Data: agentevent.ToolStartedData{
				ToolCallID: call.ID,
				Name:       call.Name,
				Arguments:  safeRawMessage(call.Arguments),
			},
		})

		wg.Add(1)
		go func(index int, tc schema.ToolCall) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				outcomes <- toolOutcome{
					index:  index,
					call:   tc,
					result: schema.ToolResult{ToolCallID: tc.ID, Output: "Error: 任务已取消", IsError: true},
				}
				return
			}
			if e.toolbox == nil {
				outcomes <- toolOutcome{
					index:  index,
					call:   tc,
					result: schema.ToolResult{ToolCallID: tc.ID, Output: "Error: 没有可用的工具系统", IsError: true},
				}
				return
			}

			toolCtx := ctx
			cancel := func() {}
			if e.cfg.ToolTimeout > 0 {
				toolCtx, cancel = context.WithTimeout(ctx, e.cfg.ToolTimeout)
			}
			defer cancel()

			// Tool Span：在超时 ctx 之上创建，保证 Span 覆盖真实执行窗口。
			toolCtx = obs.OnToolStart(toolCtx, tc.Name)

			startedAt := time.Now()
			result := e.toolbox.Execute(toolCtx, tc)
			obs.OnToolEnd(toolCtx, tc.Name, result.IsError)
			outcomes <- toolOutcome{index: index, call: tc, result: result, duration: time.Since(startedAt)}
		}(idx, call)
	}

	go func() {
		wg.Wait()
		close(outcomes)
	}()

	for outcome := range outcomes {
		results[outcome.index] = outcome.result
		emit(agentevent.Event{
			Turn: turn,
			Type: agentevent.ToolCompleted,
			Data: agentevent.ToolCompletedData{
				ToolCallID: outcome.call.ID,
				Name:       outcome.call.Name,
				Output:     outcome.result.Output,
				IsError:    outcome.result.IsError,
				DurationMs: outcome.duration.Milliseconds(),
			},
		})
	}
	return results
}

// buildMessages 组装本次请求的完整上下文。
// History 只接受 user / assistant 的纯文本消息；system 消息由引擎生成，
// 工具结果不跨 Run 传递（避免旧工具结果污染新任务）。
func buildMessages(systemPrompt string, history []schema.Message, prompt string) []schema.Message {
	messages := make([]schema.Message, 0, len(history)+2)
	if systemPrompt != "" {
		messages = append(messages, schema.Message{Role: schema.RoleSystem, Content: systemPrompt})
	}
	for _, item := range history {
		if item.Content == "" {
			continue
		}
		if item.Role != schema.RoleUser && item.Role != schema.RoleAssistant {
			continue
		}
		messages = append(messages, schema.Message{Role: item.Role, Content: item.Content})
	}
	messages = append(messages, schema.Message{Role: schema.RoleUser, Content: prompt})
	return messages
}

// safeRawMessage 保证非法 JSON 参数不会让事件序列化失败。
func safeRawMessage(raw []byte) []byte {
	if len(raw) == 0 {
		return nil
	}
	if jsonValid(raw) {
		return raw
	}
	return []byte(`"` + escapeJSONString(string(raw)) + `"`)
}
