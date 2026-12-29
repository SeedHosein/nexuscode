package engine

import (
	"context"
	"fmt"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/model"
)

func (e *Engine) budgetReached() string {
	if e.opts.MaxRequests > 0 && e.requests >= e.opts.MaxRequests {
		return fmt.Sprintf("Request budget reached (%d requests); run aborted.", e.opts.MaxRequests)
	}
	if e.opts.MaxCostUSD > 0 && e.spend >= e.opts.MaxCostUSD {
		return fmt.Sprintf("Cost budget reached ($%.2f ≥ $%.2f); run aborted.", e.spend, e.opts.MaxCostUSD)
	}
	return ""
}

// billed performs one logical completion (including discarded replies, which are
// real provider invocations and so count toward budgets), but not HTTP backoff.
func (e *Engine) billed(ctx context.Context, p model.Provider, req model.Request, stream func(string)) (model.Response, error) {
	if err := ctx.Err(); err != nil {
		return model.Response{}, err
	}
	if limit := e.budgetReached(); limit != "" {
		return model.Response{}, fmt.Errorf("%s", limit)
	}
	name := p.Name()
	mdl := e.opts.Reg.Cfg[name].Model
	if name == e.opts.Reg.Active && e.opts.Reg.Model != "" {
		mdl = e.opts.Reg.Model
	}
	if name == e.opts.ProviderName && e.Model != "" {
		mdl = e.Model
	}
	e.requests++
	resp, err := p.Complete(ctx, req, stream)
	e.opts.Session.Tokens += resp.Usage.Prompt + resp.Usage.Completion
	e.spend += estimateCost(e.opts.Pricing, name, mdl, resp.Usage)
	return resp, err
}

// recoveryCause classifies an unusable reply from real evidence, never from a
// heuristic. An empty string means the content is usable.
func recoveryCause(r model.Response) string {
	switch {
	case r.FinishReason == "content_filter" || r.FinishReason == "refusal":
		return "filtered or refused"
	case r.FinishReason == "length":
		return "output limit"
	case r.Incomplete:
		return "incomplete stream"
	case r.HasToolCalls:
		return "unsupported native tool call"
	case strings.TrimSpace(r.Content) != "":
		return ""
	case r.HasReasoning:
		return "reasoning without text"
	default:
		return "no visible text"
	}
}

func (e *Engine) recoveryPhase(msg string) { e.emit(Event{Type: "phase", Content: "recovery: " + msg}) }

func (e *Engine) recoveryCfg() model.RecoveryCfg {
	return e.opts.Reg.Cfg[e.Provider.Name()].Recovery
}

// callChain performs one logical completion with transport failover across the
// configured fallback providers. Recovery configuration is not involved here;
// transport errors are retried on the primary then the fallback chain.
func (e *Engine) callChain(ctx context.Context, req model.Request, stream func(string)) (model.Response, error) {
	e.emit(Event{Type: "status", Content: "requesting " + e.Provider.Name()})
	resp, err := e.billed(ctx, e.Provider, req, stream)
	if err == nil || !isTransportErr(err) || ctx.Err() != nil {
		return resp, err
	}
	for _, name := range e.opts.Fallbacks {
		if name == "" || name == e.Provider.Name() {
			continue
		}
		prov, berr := e.opts.Reg.Build(name)
		if berr != nil {
			continue
		}
		e.emit(Event{Type: "status", Content: "failing over to " + prov.Name()})
		fbResp, fbErr := e.billed(ctx, prov, req, stream)
		if fbErr == nil {
			e.Provider = prov
			e.opts.Session.Provider = prov.Name()
			return fbResp, nil
		}
		if ctx.Err() != nil {
			return model.Response{}, ctx.Err()
		}
		err = fbErr
	}
	return resp, err
}

func (e *Engine) recoveryFailed(resp model.Response, cause string) (model.Response, error) {
	e.recoveryPhase("paused: " + cause)
	return model.Response{}, fmt.Errorf("%w (%s: %s; prompt=%d, completion=%d tokens); check /doctor or resume with a follow-up", ErrRecoveryPaused, e.Provider.Name(), cause, resp.Usage.Prompt, resp.Usage.Completion)
}

func (e *Engine) restored(resp model.Response) (model.Response, error) {
	e.recoveryPhase("response restored")
	if e.opts.Events != nil {
		e.emit(Event{Type: "token", Content: resp.Content})
	}
	return resp, nil
}

// Only ever return validated visible text to the tool parser. Retries never
// rerun the turn or re-execute completed tool operations.
func (e *Engine) recoverCompletion(ctx context.Context, req model.Request, stream func(string)) (model.Response, error) {
	var (
		resp model.Response
		err  error
	)
	// Stage 0: primary call (streaming allowed). Transport failover handled here.
	resp, err = e.callChain(ctx, req, stream)
	if ctx.Err() != nil {
		return model.Response{}, ctx.Err()
	}
	if err != nil {
		return resp, err
	}
	cause := recoveryCause(resp)
	if cause == "" {
		return resp, nil
	}
	if e.recoveryCfg().Disabled || resp.FinishReason == "content_filter" || resp.FinishReason == "refusal" {
		return e.recoveryFailed(resp, cause)
	}

	// Stage 1: same provider, non-streaming, with effort/budget adaptation.
	req.System += "\nReturn visible text using the requested format. Use only the specified text protocol for tools. Do not repeat completed operations."
	if e.recoveryCfg().LowEffort {
		req.ReasoningEffort = "low"
	}
	if resp.FinishReason == "length" {
		ceiling := e.recoveryCfg().MaxOutputTokens
		if ceiling <= 0 {
			ceiling = 16384
		}
		used := max(req.MaxTokens, resp.Usage.Completion)
		switch {
		case used <= 0:
			req.MaxTokens = ceiling
		case used < ceiling:
			req.MaxTokens = used + min(used, ceiling-used)
		}
	}
	e.recoveryPhase(cause + "; retry without streaming")
	resp, err = e.callChain(ctx, req, nil)
	if ctx.Err() != nil {
		return model.Response{}, ctx.Err()
	}
	if err != nil {
		return resp, err
	}
	if cause = recoveryCause(resp); cause == "" {
		return e.restored(resp)
	}
	if resp.FinishReason == "content_filter" || resp.FinishReason == "refusal" {
		return e.recoveryFailed(resp, cause)
	}

	// Stage 2: local proactive-era digest of the same history, non-streaming.
	target := 12000
	if e.recoveryCfg().ContextChars > 0 {
		target = min(target, max(1024, e.recoveryCfg().ContextChars/2))
	}
	req.Messages = recoveryView(e.opts.Session.Messages, target)
	req.System += "\nContinue from the local history excerpts. Check prior results before acting."
	e.recoveryPhase(cause + "; local context digest")
	resp, err = e.callChain(ctx, req, nil)
	if ctx.Err() != nil {
		return model.Response{}, ctx.Err()
	}
	if err != nil {
		return resp, err
	}
	if cause = recoveryCause(resp); cause == "" {
		return e.restored(resp)
	}
	if resp.FinishReason == "content_filter" || resp.FinishReason == "refusal" {
		return e.recoveryFailed(resp, cause)
	}

	// Stage 3: configured fallback providers in order.
	req.MaxTokens = 0
	req.ReasoningEffort = e.Effort
	for _, name := range e.opts.Fallbacks {
		if name == "" || name == e.Provider.Name() || name == e.opts.ProviderName {
			continue
		}
		prov, berr := e.opts.Reg.Build(name)
		if berr != nil || prov.Name() == e.Provider.Name() {
			continue
		}
		e.recoveryPhase(cause + "; fallback to " + prov.Name())
		e.emit(Event{Type: "status", Content: "requesting " + prov.Name()})
		res, ferr := e.billed(ctx, prov, req, nil)
		if ctx.Err() != nil {
			return model.Response{}, ctx.Err()
		}
		if ferr != nil {
			if isTransportErr(ferr) {
				continue
			}
			return res, ferr
		}
		if c := recoveryCause(res); c == "" {
			e.Provider = prov
			e.opts.Session.Provider = prov.Name()
			return e.restored(res)
		}
		resp = res
		cause = recoveryCause(resp)
		if resp.FinishReason == "content_filter" || resp.FinishReason == "refusal" {
			return e.recoveryFailed(resp, cause)
		}
	}
	return e.recoveryFailed(resp, cause)
}
