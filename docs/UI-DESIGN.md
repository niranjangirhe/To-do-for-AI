# UI design: Mac, Windows and web

Status: **approved by the user** on 2026-12-22 and built on branch `redesign` (not released). To-do: `td_tsjhmt`.

Mockups: https://claude.ai/artifact/X3FzLCZqEvcrLTpM72DW4a (pages: Mac, Windows, Web; the main screens are clickable)

## The main decision

Today the Mac window is the web page inside a web view. That is why it behaves like Safari. This design gives each platform its own interface over the same server and REST API.

| | Mac | Windows | Web |
|---|---|---|---|
| Built with | SwiftUI, no web view | The existing WPF app with its Fluent theme, no web view | The existing React viewer |
| Look | Liquid Glass sidebar and toolbar, system font | Mica window, Segoe UI | Current paper, ink and green |
| Layout | Sidebar, list, to-do | Navigation pane, list, to-do | Cards, with the to-do beside them or on its own page |
| Quick access | Menu bar panel, Quick Add, notifications | Tray panel, quick add, notifications with a reply box | Command palette |

What this costs: three interfaces to maintain instead of one. It replaces decision D5 in `MAC-APP-PLAN.md`, and it replaces the web-view list window already built on the `windows-app` branch.

Liquid Glass needs macOS 26. The app supports macOS 14, so older versions get standard system materials with the same layout.

## The problems you reported

| Problem | Cause | In this design |
|---|---|---|
| Two-finger swipe plays a back animation | `allowsBackForwardNavigationGestures = true` in `ListWindow.swift:68` | There is no page history. Swiping a row shows Copy and Done. |
| Only a card's title opens it | In Simple view the link covers only the title line (`SimpleRow`, `ItemList.tsx:104`) | The whole row or card opens the to-do, on every platform |
| No way to copy the ID or prompt | Not built | One click or one shortcut copies the prompt. The ID has its own button. |
| No way to create, edit or tick off | The viewer only reads data | New, Edit and Done on every platform, with Undo |

The first two could also be fixed in the current app before the redesign ships.

## Who it is for

- **Hands-off:** the menu bar or tray shows what needs them. A notification arrives only when an agent asks something.
- **Light:** New to-do asks for a title and who it is for (me, an agent, someone else). Progress is the agent's last step in words, never a percentage.
- **Power:** copy the prompt from the keyboard, see what is running, and search or run commands from the palette.

Everyone gets the same screen, so the Simple / Advanced switch goes away. The ID is looked up often, so it sits at the top; the context is at the bottom.

## Behaviour

- **Order:** Needs you, Running, Ready to start. Done is its own view.
- **Filter (Mac and Windows):** the sidebar picks a status or a project, and a button above the list narrows that down by the other one: `Project: All` in Overview and the statuses, `Status: All open` in a project, where it also offers Done. The menu says how many to-dos each choice has, except for Done. The filter stays while moving from one status to another or from one project to another, and starts over between the two. A search has badges of its own instead. A new to-do starts in the project on screen.
- **Search:** looks through every to-do, finished ones too, whatever the sidebar shows. The results are one list, best match first, without group headings, and the first one is opened. "Best matches" have every word in the title, summary or notes; the rest is found only with the help of the context. An ID, alone or in a pasted "Start the to-do td_xxxxxx", shows only that to-do. The order comes from the server, so the agents get it too. On the web, the command palette shows the first results, and "Show every match" opens the search in the list, with its own field and the badges; there nothing is opened by itself.
- **Search badges:** under the search field while something is typed. One of `Best matches`, `Context` and `All` is on, or for an ID one of `This to-do`, `Linked` and `Mentions`; each has its number, and is hidden at 0 unless it is on. With words there are also `Exact phrase`, `Not done` and `Project: All`. With no best match, the context's results are shown by themselves. A quiet line after the results says what else there is ("12 more in the context", "Mentioned in 2 other to-dos") with Show. When the badges leave nothing, the list says so and offers Clear Filters. Typing on keeps them; clearing the field, or going from words to an ID, starts over. On Windows, Tab goes from the search field to the badges, past the commands in between.
- **First to-do:** a list that never had a to-do says "Try it out", with a prompt to paste into the agents that are connected, by name, and Copy Prompt. The to-do then appears by itself. Without a connected agent it offers to connect one. New To-do and the online list are links below. The web can't connect agents or change where the list is kept: it says where to connect one, and has only New to-do. A list where everything is finished isn't a first start.
- **Tab (Mac):** with keyboard navigation on in System Settings, Tab goes through the list, the sidebar, the open to-do and the toolbar, from the start. The window works out the order at each Tab, because SwiftUI adds its columns and rows too late for AppKit.
- **Copied prompt:** `Start the to-do td_xxxxxx`, with a confirmation. If the browser refuses clipboard access, show the text selected so it can be copied by hand.
- **Done:** happens at once, with Undo for 6 seconds. Deleting asks first.
- **Answering an agent (0.6):** a to-do with an open question needs you, whatever its status. Each question has its own reply box; answered ones stay visible with who answered ("You answered", "Codex answered for you") and can be changed. A blocked to-do without a question of its own shows the agent's last note, as before; its answer is saved as a progress step and it becomes open again. The app can't wake an agent, so it offers the prompt to copy.
- **Linked to-dos (0.6):** listed with how they belong together and their status; a click opens one. The apps show links, agents make them.
- **Questions and warnings from the app** are drawn in its own design, never as a system dialog.
- **Editing while an agent works:** allowed. The change appears in Progress so the agent can see it.
- **An open to-do (`td_n3a0yg`)** starts with title, status, the ID with a copy button, priority and tags, and the last change with who made it. The ID is also on every row of the list. Links say who added them, and a question closed without an answer says when. All of it was already recorded; nothing is recorded for display only.
- **Context** has two commands beside its title: Copy, which copies all of it as Markdown without opening it, and Show or Hide. Selected text copies as plain text, on Windows without the tables that scroll sideways and without list marks.
- **Progress** has the steps and the changes to the context in one timeline, newest first, with the chat a step came from.
- **Long text** (over 400 characters or 6 line breaks) in progress, your notes, and earlier questions and answers is cut to five lines with "Show more". A question that waits for you is always shown in full. Of more than 10 progress entries the newest 10 show, with "Show more" for the rest. What was opened stays open when something changes.
- **Activity (Mac and Windows):** what happened to all to-dos, as the last view in the sidebar, in the list's place with the clicked to-do beside it. Newest first, 100 at a time. The Mac also has it as a window (Window > Activity).
- **Someone else:** a plain name on the to-do. Real sharing belongs to `td_h6ndpz`.
- **Notifications:** one per question, whose reply answers that question; on for questions, off for finished work, changeable in Settings.

| Action | Mac | Windows | Web |
|---|---|---|---|
| New | ⌘N | Ctrl N | N |
| Copy prompt | ⇧⌘C | Ctrl Shift C | C |
| Done | ⌘Return | Ctrl Enter | E |
| Search | ⌘F | Ctrl F | ⌘K or Ctrl K |
| Undo | ⌘Z | Ctrl Z | Undo button |
| Quick add from anywhere | ⌃⌥Space | Win Alt N | None |

The two "from anywhere" shortcuts still need checking against other apps' shortcuts.

## Server changes

None are needed to build these designs. "Needs you" uses the existing `blocked` status, and the last step comes from `GET /items/{id}`.

Worth adding later: a dedicated way for agents to ask a question, and `for` and the last step in list results.

## Building it

One independent to-do per platform: `td_2c88hf` (Mac), `td_zsezjz` (Windows), `td_h9ehqa` (web).

Left for later: selecting several to-dos, saved views, sorting, tag filters, starting an agent from the app.

Not drawn yet: Settings (`td_dwx17n`), loading, the edit form, and the empty and offline states on Windows and web.

## Decided on 2026-12-22

The user approved the three designs, including a separate native interface for Mac and Windows.
