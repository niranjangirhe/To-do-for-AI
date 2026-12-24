# To-do for AI: Use Cases and Positioning

Who uses To-do for AI, for what, and how we talk about it on the website.
For scope and decisions, see [DESIGN.md](./DESIGN.md). For the build plan, see [PLAN.md](./PLAN.md).

---

## Use cases

### Human → agent

- **Park an idea with its full context.** "We'll do this next month; save everything we just worked out." This is the core use case.
- **Build up a spec over time.** A feature is discussed across several sessions over weeks; each one adds to the same item's context. When it's time, the agent starts with all of it.
- **Delegate with a recipient.** "This one is for Codex." The item names the agent that should pick it up.

### Agent → human

- **Out-of-scope findings.** "While fixing X, I noticed Y is broken." The agent files it instead of mentioning it in chat where it gets lost.
- **Questions that need a person.** The agent reaches a decision only the user can make, files it as waiting on the user with the question, and moves on. Especially useful when nobody is watching the session.
- **Things to verify.** "Done, but please test the payment flow manually on staging."

### Agent → agent

- **Switch tools when a usage limit is reached.** Out of Claude Code usage? Hand off and continue in Codex without explaining everything again.
- **Same agent, new session.** The context window is full or the day ends: the agent saves its place, and the next session picks up from there. It's a handoff to itself.
- **Planner → worker.** A strong model plans and writes detailed to-dos; a cheaper or faster model works through them.
- **Specialists.** Hand off between agents that are better at different things (frontend, a particular codebase, reviews).

### Records over time (a side effect of normal use)

- **A log of why things were done.** Decisions, rejected options, and the final "what was done and where" note explain the code months later.
- **Memory that isn't tied to one AI vendor.** Project knowledge stays with the user, not inside one company's chat history.

### Later (needs sync or hosting, V2+)

- **Team collaboration.** A teammate's idea arrives with its full context; bug reports include the steps to reproduce.
- **Chat apps.** Start research in Claude or ChatGPT on a phone, then carry it out in Claude Code at a desk.
- **Background agents.** Cloud or scheduled agents work through the queue overnight; the user reviews in the morning.

---

## Marketing angles

| Message | Story it tells |
|---|---|
| **Never lose the context.** | The core promise: ideas and work in progress keep everything needed to act on them later. |
| **Switch AI tools without starting over.** | The usage-limit story. Anyone who uses more than one agent feels this. Likely the strongest hook. |
| **Your agents report back.** | Agent-to-human items: questions, findings, things to verify. |
| **One list for you and all your AIs.** | Works with Claude Code, Codex, Antigravity, and others. Not tied to any vendor. |
| **Teams (coming soon).** | Signals where the product is going. |

**Demo idea:** save an idea in Claude Code, then start Codex with it in one line:
`codex "Start the to-do td_8f2k"`
