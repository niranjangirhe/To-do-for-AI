import { Link } from '../Link'
import { guidePath } from '../routes'
import { Chat, Check, Checks, Prompt, Say, Shot, Step, Steps, Tip, type Section } from './parts'

export const sections: Section[] = [
  {
    id: 'install',
    title: 'install it and click set up',
    body: (
      <>
        <p>
          <Link to="#download">Download the app</Link> for your computer. On a Mac, drag it into
          Applications. On Windows, run the installer. Open it and click <strong>Set Up</strong>.
        </p>
        <p>Setup does four things for you, and shows a tick as each one finishes:</p>
        <Checks>
          <Check>It starts a small server on your computer. Your list lives there.</Check>
          <Check>
            It connects the agents you have: Claude Code, Codex, Antigravity and Antigravity IDE.
          </Check>
          <Check>
            It installs the <code>todo</code> command for your terminal. Your Mac may ask for your
            password once for this.
          </Check>
          <Check>It asks if it may notify you when an agent has a question.</Check>
        </Checks>
        <p>
          Then it asks where to keep your list. Choose <strong>Only on this Mac</strong> (or{' '}
          <strong>this PC</strong>). There is nothing more to set up, it works offline, and you
          can <Link to={guidePath('online-list')}>move it online later</Link>.
        </p>
        <Tip title="one thing to do">
          <p>
            If an agent was open while you did this, close it and open it again. Agents look for
            new connections when they start.
          </p>
        </Tip>
        <p>
          Your list is still empty, so the app gives you something to try. Press{' '}
          <strong>Copy Prompt</strong>, paste it into a new chat with your agent, and watch your
          first to-do appear by itself.
        </p>
        <Prompt>
          Add a to-do to my To-do for AI list: plan a weekend trip. Include a short summary and
          three things to decide.
        </Prompt>
      </>
    ),
  },
  {
    id: 'save',
    title: 'save a plan from a chat',
    body: (
      <>
        <p>
          Open one of your agents and work on something as you normally would. When you reach a
          plan you want to keep for later, ask the agent to save it.
        </p>
        <Prompt>Save what we just worked out as a to-do for later.</Prompt>
        <p>
          The agent writes the to-do for you. It gives it a short title, a summary, and the full
          plan: what you want, what you decided and why, which files are involved, and how to tell
          when it is done. Then it tells you the to-do's ID.
        </p>
        <Chat>
          <Say who="you">Save what we just worked out as a to-do for later.</Say>
          <Say who="agent">Saved as td_8f2k: “Add dark mode to the app”.</Say>
        </Chat>
        <p>You can close the chat now. Nothing is lost.</p>
      </>
    ),
  },
  {
    id: 'look',
    title: 'look at what was saved',
    body: (
      <>
        <p>
          Open To-do for AI. Your new to-do is under <strong>Ready to start</strong>. Click it and
          read what the agent wrote. The top is for you: a title and a short note. Below it is
          the <strong>context</strong>, with the whole plan.
        </p>
        <Shot
          file="mac-main.webp"
          width={1120}
          height={700}
          alt="The Mac app. The list is grouped into Needs you, Running and Ready to start, and the open to-do shows its notes and progress."
          caption="the list on the left, the open to-do on the right"
        />
        <p>
          The app sorts everything into three groups: <strong>Needs you</strong> for questions
          from agents, <strong>Running</strong> for work an agent has started, and{' '}
          <strong>Ready to start</strong> for the rest.
        </p>
      </>
    ),
  },
  {
    id: 'start',
    title: 'start it in any agent',
    body: (
      <>
        <p>
          When you want the work done, tomorrow or next month, you don't explain anything again.
        </p>
        <Steps>
          <Step title="Press Copy Prompt on the to-do">
            <p>
              It copies one short line. The shortcut is <kbd>⇧⌘C</kbd> on Mac and{' '}
              <kbd>Ctrl+Shift+C</kbd> on Windows.
            </p>
          </Step>
          <Step title="Paste it into an agent">
            <p>Any connected agent works. It does not have to be the one that saved the to-do.</p>
            <Prompt label="this is what gets pasted">Start the to-do td_8f2k</Prompt>
          </Step>
          <Step title="Let it work">
            <p>
              The agent reads the whole plan by itself and starts. The to-do moves to{' '}
              <strong>Running</strong>, and each step the agent finishes shows up
              under Progress. When it is done, it ticks the to-do off and leaves a note saying
              what was done and where.
            </p>
          </Step>
        </Steps>
      </>
    ),
  },
  {
    id: 'answer',
    title: 'answer when the agent asks',
    body: (
      <>
        <p>
          Sometimes an agent reaches a decision only you can make. It doesn't guess. It writes its
          question on the to-do, and the to-do moves to <strong>Needs you</strong>.
        </p>
        <Shot
          file="mac-panel.webp"
          width={430}
          height={649}
          size="small"
          bare
          alt="The menu bar panel, with two questions under Needs you and two to-dos under Running."
          caption="the menu bar shows what is waiting for you"
        />
        <p>
          You get a notification with a box to reply in. You can also open the to-do in the app
          and answer there.
        </p>
        <Tip title="good to know">
          <p>
            Your answer is saved on the to-do, but it doesn't wake the agent. The app offers the
            prompt again: paste it into the agent when you want the work to continue.
          </p>
        </Tip>
      </>
    ),
  },
  {
    id: 'add',
    title: 'add a to-do yourself',
    body: (
      <>
        <p>
          Not everything starts in a chat. Press <kbd>⌃⌥Space</kbd> on Mac or{' '}
          <kbd>Win+Alt+N</kbd> on Windows, from any app, and type.
        </p>
        <Shot
          file="mac-quick-add.webp"
          width={610}
          height={212}
          size="small"
          bare
          alt="The Quick Add bar with a to-do typed in, and buttons to choose who it is for and its project."
        />
        <p>
          Choose who it is for: you, an agent, or someone else. <kbd>Return</kbd> adds it and you
          are back in what you were doing. <kbd>⌘Return</kbd> on Mac, or <kbd>Ctrl+Enter</kbd> on
          Windows, adds it and copies the prompt, ready to paste into an agent.
        </p>
        <p>
          That is all of it: save, start, answer, add. Next, see{' '}
          <Link to={guidePath('good-to-dos')}>how to write to-dos an agent can finish</Link>.
        </p>
      </>
    ),
  },
]
