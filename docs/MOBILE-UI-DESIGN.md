# UI design: iOS and Android

Status: **approved by the user** on 2026-12-25. Nothing is built. To-do: `td_49ndmp`.

Mockups: https://claude.ai/artifact/YA8AE6BGCpmtBCoBn7u1sB (pages: [iOS](https://claude.ai/artifact/YA8AE6BGCpmtBCoBn7u1sB#page-ios), [Android](https://claude.ai/artifact/YA8AE6BGCpmtBCoBn7u1sB#page-android); the main screens are clickable). Where this document and the mockups differ, this document counts.

It covers how the apps look and behave. How a phone reaches the database, and whether anything can send it a notification, belongs to the mobile plan, `td_sg00rg`. That plan has to be approved before building starts.

## The main decision

Each app gets its own native style over the same list, as on the desktop ([UI-DESIGN.md](UI-DESIGN.md)). Content, order, wording and limits are the same everywhere; only the look and the controls differ.

| | iOS | Android |
|---|---|---|
| Look | Liquid Glass | Material 3 Expressive |
| Oldest system | iOS 26, so no second look for older ones | Not decided |
| Color | The product's green | The product's green, never the wallpaper's colors |
| Main navigation | Floating glass tab bar, with Search as its own button beside it | Navigation bar at the bottom |
| Search | A screen, with its field above the tab bar | A button at the top, opens a search bar |
| New to-do | Green + at the top right | Large + button at the bottom right |
| Actions on a to-do | Edit and More at the top; Copy Prompt and Done at the bottom | A floating toolbar at the bottom with Done, Edit, More and Copy prompt |
| Status headings | Icon and colored title | Icon in a shape: a different one for each status |
| Capitals on buttons | Copy Prompt, New To-do | Copy prompt, New to-do |

- **Glass belongs on what floats:** tab bar, buttons, menus and sheets. The list and the to-do itself are plain. Use the system components so the app picks up the glass by itself.
- **Expressive shapes** are used for status icons, the badge on a question and the loading sign. Reportedly the moving loading sign and the shape library are still experimental in Compose Material 3 1.5.0. Check before building on them.
- Both apps have a light and a dark look, following the system.

## Getting around

Four tabs, in this order. The app opens on the first.

| Tab | Shows |
|---|---|
| **Needs you** | Every open question, each with its own answer box, then what is running. The tab carries the number of questions. |
| **To-dos** | Needs you, Running, Ready to start. A filter by project. Done appears with "Show Done". |
| **Projects** | Each project with its open to-dos and how many need you. A tap opens To-dos with that filter. |
| **Activity** | What happened to all to-dos. |

Settings is a button at the top of each tab.

**iPad and Android tablet:** sidebar, list and to-do side by side, as on the desktop. The sidebar has Overview, the four statuses, Activity below Done, then the projects. Activity takes the place of the list; the to-do stays beside it.

## A row in the list

1. Title
2. Status: "2 questions for you", or the agent's last step in words. Never a percentage.
3. ID on the left, time on the right

The whole row opens the to-do, also a tap on the ID. The circle in front ticks it off. Swiping left shows **Copy** (the prompt) and **Done**. Question cards show the title and ID of their to-do too.

## An open to-do

In this order:

1. Title, then status, who it is for and project
2. **ID with a copy button**, priority, tags
3. Summary, then "Last changed by Claude Code, 5 min ago"
4. Open questions, each with its own answer box
5. Notes, the user's own
6. Earlier questions with their answers. Without one: "Closed without an answer, Yesterday"
7. Linked to-dos: how they belong together, status, title and "Added by Claude Code, Yesterday". A sibling has no "Added by", because nobody links siblings.
8. Progress
9. Notes for the agent, folded, with "Earlier versions (2)" when there are any

**Progress** is newest first: what happened, the note, who and when, and "Chat: …" when the chat is known. Changes to the notes for the agent are part of it. It shows 10 entries, then "Show more".

**Long text** is cut to five lines with "Show more" and "Show less": over 400 characters or more than 6 line breaks. This goes for the user's notes, progress notes, and earlier questions and answers. An open question is always shown in full. What was unfolded stays unfolded when the to-do refreshes.

**Earlier versions** open in a sheet: every version with its author and time, newest open. "Show what changed" marks added and removed lines and is on at first.

## Activity

Newest first, across all to-dos. Each entry shows the to-do's title on one line, the time, what happened and by whom, and the chat. A tap opens the to-do, and Back returns here. It updates by itself and loads older entries while scrolling. Empty: "Nothing has happened yet."

## Behaviour

The rules in [UI-DESIGN.md](UI-DESIGN.md#behaviour) apply. On the phone this means:

- **Copy prompt:** `Start the to-do td_xxxxxx`, with a confirmation.
- **Done:** at once, with Undo for 6 seconds. Deleting asks first, in the app's own design.
- **Answering:** possible on the start screen, in the to-do and from the notification. Afterwards the app offers the prompt to copy, because it can't wake an agent.
- **New to-do:** title, who it is for (me, an agent, someone else) and project.
- **Notifications:** one per question, with a reply box that answers that question. Finished work never sends one. They can be turned off in Settings.

## Connecting to the list

The phone works only with the online database. There is no "only on this device" choice, no agent setup and no server to start or stop.

1. The first screen explains three steps: open the app on the computer, choose **Settings › Your List › Connect a Phone**, scan the code.
2. "Enter the Address Instead" asks for address and password.
3. The password is kept in the Keychain (iOS) or encrypted on the device (Android).

**Connect a Phone doesn't exist yet.** It is new work in the Mac and Windows apps, and the code it shows contains access to the whole list. `td_sg00rg` has to settle what is in it and how long it is valid.

## When something is missing

| Situation | Shown |
|---|---|
| Empty list | "No to-dos yet", with a button to add one |
| Database asleep | "Opening your list. The database was asleep. This takes a few seconds." Not an error |
| Database unreachable | Which address doesn't answer, Try Again, Settings |
| List made by a newer version | "Update the app". The app doesn't open the list |
| No network | "You're offline. This is your list from 10:42." It can be read but not changed |
| Wrong password | The sentence below the fields, which keep what was typed |

The offline list is what was loaded while the app was open. Settings says that nothing is kept on the phone, and that stays true. If `td_sg00rg` decides on a synced copy instead (see `td_n3a0yg`), this row and that sentence change.

For all database errors, use the sentences in `Explain` in `internal/store/check.go`, with "this phone" where they say "this computer".

## Colors

Main values from the mockups. The rest is in the styles of `Main.dc.html` and `Android.dc.html` there.

| | iOS light | iOS dark | Android light | Android dark |
|---|---|---|---|---|
| Background | `#eef2ef` | `#0b0d0c` | `#f4fbf4` | `#0e1510` |
| Text | `#1d1d1f` | `#f2f4f3` | `#161d18` | `#dde5dd` |
| Green, for buttons | `#26744a` | `#2a7d50` | `#1f6b43` | `#8ed6aa` |
| Needs you | `#944c00` | `#ffb866` | `#8a4b00` | `#ffb866` |
| Running | `#1b5fa3` | `#85bfff` | `#1b5fa3` | `#a3c9ff` |

Touch targets are at least 44 points on iOS and 48 dp on Android, also where the visible button is smaller, such as the ID.

## Not drawn yet

- The full edit form. The mockup edits only title and project.
- "Change answer" on an answered question, which the desktop apps have.
- Search and Settings on tablets, and the empty and error states there.
- Landscape on phones, and very large text sizes.
- Activity while it is empty or loading older entries.

Left for later: home screen widgets and a quick-add shortcut.

## Building it

`td_3ffpry` (iOS) and `td_720sz0` (Android), after `td_sg00rg`. Keep names and sentences the same as on the desktop: `apps/mac/Sources/TodoCore/Wording.swift` and `Groups.swift`.

## Decided on 2026-12-24 and 2026-12-25

The user decided on one native style per app, Liquid Glass on iOS and Material on Android, and on the online database only. By approving the mockups on 2026-12-25 they also confirmed: Material 3 Expressive in the product's green, iOS 26 or later, notifications with a reply box, no widgets or quick-add shortcut for now, the start screen and tabs, connecting by code, the read-only list while offline, and the same to-do screen and Activity as on Mac and Windows.
