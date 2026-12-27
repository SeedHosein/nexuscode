package tui

// Company mode launch plumbing (FR-21): builds the company runtime on top of
// the current session's engine, runs the hierarchy in the background and
// opens the company surface (graph + chats + permission sidebar).

import (
	"fmt"
	"strings"

	"github.com/SeedHosein/nexuscode/internal/engine"
)

// companyChain resolves a stashed /company request (from the REPL or chained
// out of fullscreen) and opens the company surface.
func (u *UI) companyChain() error {
	req := strings.TrimSpace(u.companyTask)
	u.companyTask = ""
	switch {
	case req == "open" || req == "open ":
		return u.companyOpen("")
	case strings.HasPrefix(req, "open"):
		return u.companyOpen(strings.TrimSpace(strings.TrimPrefix(req, "open")))
	case strings.HasPrefix(req, "run "):
		return u.companyRunChain(strings.TrimSpace(strings.TrimPrefix(req, "run ")))
	}
	if req == "" {
		return nil
	}
	return u.companyRunChain(strings.Trim(req, `"`))
}

// companyOpen reopens a saved company run as a live, continuable company.
// Empty id = newest. Any finished, failed or interrupted node can be steered
// from the graph/chats, and broadcast continues every agent in the company.
func (u *UI) companyOpen(id string) error {
	st, err := engine.LoadCompany(u.a.Root, id)
	if err != nil {
		fmt.Println("company:", err)
		return nil
	}
	opts := engineOptsFor(u)
	opts.Events = nil // Company owns the screen; nodeEvents feeds the graph and chats.
	eng, err := u.a.NewEngine(opts, u.sess)
	if err != nil {
		fmt.Println("engine:", err)
		return nil
	}
	ctx, done := u.turnContext()
	u.companyCancel = done
	comp := engine.ResumeCompany(eng.OptionsCopy(), *st, engine.CompanyOpts{
		Task: st.Task, RootAgent: st.RootAgent,
		MaxParallel: st.MaxParallel, MaxDepth: st.MaxDepth, MaxAgents: st.MaxAgents,
		AllowedProviders: st.AllowedProviders, AllowedModels: st.AllowedModels,
	})
	comp.Open(ctx)
	u.companyLive = comp
	fmt.Println(u.paint("company reopened — every node can be continued (i message · b broadcast · q back)"))
	serr := u.companySurface(comp, comp.State())
	u.companyLive = nil
	u.companyCancel = nil
	comp.Shutdown()
	done()
	return serr
}

// companyRunChain starts a live company run and opens its surface. Exiting
// the surface while the run is active stops it (partial reports are kept).
func (u *UI) companyRunChain(task string) error {
	if strings.TrimSpace(task) == "" {
		fmt.Println("usage: /company \"task\"")
		return nil
	}
	opts := engineOptsFor(u)
	opts.Events = nil // Company owns the screen; nodeEvents feeds the graph and chats.
	eng, err := u.a.NewEngine(opts, u.sess)
	if err != nil {
		fmt.Println("engine:", err)
		return nil
	}
	// root persona: the company default is director (FR-21)
	root := "director"
	if u.agent != "" {
		root = u.agent
	}
	ctx, done := u.turnContext() // Ctrl+C in the REPL stops the company too
	u.companyCancel = done
	comp := engine.NewCompany(eng.OptionsCopy(), engine.CompanyOpts{
		Task:      task,
		RootAgent: root,
	})
	u.companyLive = comp
	fmt.Println(u.paint("company starting — root agent: " + root))
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		_, _ = comp.Run(ctx)
		done() // release the busy flag when the run ends on its own
	}()
	serr := u.companySurface(comp, comp.State())
	comp.Shutdown()
	<-runDone
	// after the surface: report the outcome into the REPL transcript
	st := comp.State()
	fmt.Println()
	fmt.Println(engine.RenderTree(&st))
	fmt.Println()
	if rootNode := st.Nodes[st.Root]; st.Paused() {
		fmt.Println(u.paint("company paused — resume: /company open " + st.ID))
	} else if st.Done && rootNode != nil && rootNode.Status != "stopped" {
		fmt.Println(u.paint("company finished — history: /company open " + st.ID))
		if ex := firstLineStr(st.Final); ex != "" {
			fmt.Println(u.paint("final: " + ex))
		}
	} else {
		fmt.Println(u.paint("company stopped — partial reports stay in the graph (/company open " + st.ID + ")"))
	}
	u.companyLive = nil
	u.companyCancel = nil
	return serr
}
