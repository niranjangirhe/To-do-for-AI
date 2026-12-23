<!-- Draft. Released once the Windows app has the Your List settings too: then rename this file to v<version>.md, replace VERSION, and update the Windows part. -->


To-do for AI VERSION brings redesigned, native apps for Mac and Windows, and lets you choose in the Mac app where your list is kept.

## What's new
- **New design on Mac, Windows and the web page.** A native list window with what needs you first, a panel in the menu bar or tray, Quick Add, and answering your agents' questions from a notification.
- **Choose where your list is kept (Mac).** Settings › **Your List**: only on this Mac, in an online database you own such as Neon or Supabase, or a list someone shares with you. Test the connection before you use it; if a switch fails, you stay on the list that worked.
- **Your to-dos can come along.** When you switch, the app says how many to-dos the other list doesn't have yet and offers to copy them. Nothing is copied twice, and the list you leave stays as it is.
- **Clearer problems.** If your online list can't be reached, the app says why and what to do.
- **New commands** for the same things: `todo config test database`, `todo config set database` and `todo copy`.

On Windows, the Your List settings come in a later version. Until then, use the commands above. See [Where your list is kept](https://github.com/niranjangirhe/To-do-for-AI#where-your-list-is-kept).

## Good to know
- Copying happens once; it doesn't keep two lists in step.
- Online lists were tested with Neon. Supabase should work with its Session pooler address, but isn't tested yet.
- Coming from 0.1? Your old items aren't moved over. They stay in `todo.db` in the data folder.

## Install on a Mac (macOS 14 or later, Apple Silicon or Intel)
1. Download `To-do-for-AI-VERSION.dmg` and drag **To-do for AI** into Applications.
2. Open it. The app isn't notarized yet, so macOS blocks the first launch: open **System Settings › Privacy & Security** and click **Open Anyway**.
3. On the setup screen, click **Set Up** to connect Claude Code, Codex and Antigravity and install the `todo` command.

Already installed? Choose **Check for Updates…** in the app's menu.

## Install on Windows (10 or 11)
Download and run `To-do-for-AI-VERSION-windows-setup.exe`. It isn't signed yet: if Windows shows "Windows protected your PC", choose **More info › Run anyway**.

`SHA256SUMS.txt` lists checksums for the Mac downloads.
