import { Link } from '../Link'
import { guidePath } from '../routes'
import { Chat, Prompt, Say, Shortcuts, Shot, Tip, type Section } from './parts'

export const sections: Section[] = [
  {
    id: 'needs-you',
    title: '1. start with what needs you',
    body: (
      <>
        <p>
          An agent that is waiting for your answer does nothing until it gets one. So the first
          thing to look at is <strong>Needs you</strong>. On a Mac, the number beside the icon in
          your menu bar is how many questions are waiting. On Windows, click the icon in the tray
          to see them.
        </p>
        <Shot
          file="mac-panel.webp"
          width={430}
          height={649}
          size="small"
          bare
          alt="The menu bar panel, with two questions under Needs you and two to-dos under Running."
        />
        <p>
          Answer them, then paste the prompt back into the agent. Two minutes from you can unblock
          an hour of work.
        </p>
      </>
    ),
  },
  {
    id: 'notice',
    title: '2. let agents write down what they notice',
    body: (
      <>
        <p>
          While fixing one thing, an agent often sees another: a page that breaks on small
          screens, a test that was already failing. In a chat, that remark scrolls away. On your
          list, it stays.
        </p>
        <p>
          Connected agents do this by themselves. You can also ask for it, which helps when you
          want the agent to stay on its task.
        </p>
        <Prompt>If you notice other problems, add them to my list. Don't fix them now.</Prompt>
      </>
    ),
  },
  {
    id: 'verify',
    title: '3. ask for a to-do when something needs your eyes',
    body: (
      <>
        <p>
          Some things an agent can't check: how a page feels on your phone, whether a payment
          really goes through. Ask it to leave you a to-do for those.
        </p>
        <Chat>
          <Say who="you">When you're done, add a to-do for me with what I should test by hand.</Say>
          <Say who="agent">
            Done. I added “Test the new checkout on a phone” for you, with the three things to
            try.
          </Say>
        </Chat>
        <p>To-dos can be for you, for an agent, or for someone else. Your list shows who.</p>
      </>
    ),
  },
  {
    id: 'ask',
    title: '4. ask your agent what is waiting',
    body: (
      <>
        <p>You don't have to open the app to pick the next thing. Ask in the chat.</p>
        <Prompt>What's open on my list for this project?</Prompt>
        <p>
          The agent reads only the short summaries, so this is quick. Then start one by describing
          it. You don't need the ID.
        </p>
        <Prompt>Start the to-do about dark mode.</Prompt>
        <Tip title="why it finds the right ones">
          <p>
            A to-do saved from inside a project folder is filed under that project. An agent
            working in the same folder later finds that project's to-dos.
          </p>
        </Tip>
      </>
    ),
  },
  {
    id: 'shortcuts',
    title: '5. learn four shortcuts',
    body: (
      <>
        <p>These cover almost everything you do in the app.</p>
        <Shortcuts
          rows={[
            ['Add a to-do from any app', '⌃⌥Space', 'Win+Alt+N'],
            ['Copy the prompt', '⇧⌘C', 'Ctrl+Shift+C'],
            ['Mark as done', '⌘Return', 'Ctrl+Enter'],
            ['Search', '⌘F', 'Ctrl+F'],
          ]}
        />
        <p>
          Marking something done can be undone for a few seconds, with <kbd>⌘Z</kbd> or{' '}
          <kbd>Ctrl+Z</kbd>.
        </p>
      </>
    ),
  },
  {
    id: 'commands',
    title: '6. use the ready-made commands',
    body: (
      <>
        <p>
          To-do for AI gives your agents three ready-made commands. In Claude Code they are slash
          commands. Type <kbd>/</kbd> and then <code>todo-for-ai</code> to find them.
        </p>
        <dl className="defs">
          <div>
            <dt>
              <code>save-for-later</code>
            </dt>
            <dd>Saves what you were just discussing, with the full plan.</dd>
          </div>
          <div>
            <dt>
              <code>pull</code>
            </dt>
            <dd>Picks up a to-do. Give it an ID or a few words, or nothing to see the list.</dd>
          </div>
          <div>
            <dt>
              <code>handoff</code>
            </dt>
            <dd>
              Writes a <Link to={guidePath('handoffs')}>handoff</Link> for unfinished work.
            </dd>
          </div>
        </dl>
        <p>They do what the plain sentences in these guides do. Use whichever is quicker for you.</p>
      </>
    ),
  },
  {
    id: 'terminal',
    title: '7. use it from a terminal or a browser',
    body: (
      <>
        <p>
          Setup installs a <code>todo</code> command. It is handy when you are already in a
          terminal.
        </p>
        <pre className="code">
          <code>
            {'todo add "Check the rate limits" --summary "…"\n'}
            {'todo status        # is everything running?\n'}
            {'todo open          # your list in a browser'}
          </code>
        </pre>
        <p>
          <code>todo open</code> shows the same list as a web page. Press <kbd>⌘K</kbd> or{' '}
          <kbd>Ctrl+K</kbd> there to search it and run commands from the keyboard.
        </p>
      </>
    ),
  },
  {
    id: 'record',
    title: '8. read the trail later',
    body: (
      <>
        <p>
          Every to-do keeps its history: who created it, each step, your answers, and a last note
          saying what was done and where. Nothing in it is ever rewritten.
        </p>
        <p>
          Months later, when you wonder why something was built the way it was, the answer is in{' '}
          <strong>Done</strong>: the decision, the idea you rejected, and the agent that made the
          change. It doesn't depend on any one AI company keeping your chat history.
        </p>
      </>
    ),
  },
  {
    id: 'everything',
    title: '9. put the rest of your life on it too',
    body: (
      <>
        <p>
          It is a normal to-do list as well. “Book the dentist” fits beside “Add dark mode”. One
          list means one place to look, and Quick Add is the fastest way to get something out of
          your head.
        </p>
        <p>
          To-dos that don't belong to a project stay under <strong>No project</strong>, apart from
          your code.
        </p>
      </>
    ),
  },
]
