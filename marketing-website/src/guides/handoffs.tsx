import { Link } from '../Link'
import { guidePath } from '../routes'
import { Chat, Check, Checks, ContextCard, Prompt, Say, Step, Steps, Tip, type Section } from './parts'

export const sections: Section[] = [
  {
    id: 'what',
    title: 'what a handoff is',
    body: (
      <>
        <p>
          A to-do holds a plan for work that hasn't started. A handoff holds work that is{' '}
          <em>half done</em>. It is a note from one agent to the next: this is finished, this is
          left, here is where everything is.
        </p>
        <p>
          It sits on your list like any other to-do, and it starts the same way. The difference is
          what the agent writes into it.
        </p>
      </>
    ),
  },
  {
    id: 'when',
    title: 'when to ask for one',
    body: (
      <>
        <Checks>
          <Check>
            <strong>You are almost out of usage.</strong> Hand off, open another agent, carry on.
          </Check>
          <Check>
            <strong>The chat got long.</strong> The agent is slower and starts to forget the
            beginning. A fresh chat with a handoff works better than a tired one.
          </Check>
          <Check>
            <strong>You are stopping for the day.</strong> Tomorrow's chat starts where today's
            ended.
          </Check>
          <Check>
            <strong>Another agent is better at the next part.</strong> One plans, another builds,
            a third reviews.
          </Check>
        </Checks>
        <Tip title="don't wait for zero">
          <p>
            Writing a handoff takes a little usage too. Ask when you see the first warning, not
            when the agent has already stopped answering.
          </p>
        </Tip>
      </>
    ),
  },
  {
    id: 'ask',
    title: 'ask for it',
    body: (
      <>
        <Prompt>I'm almost out of usage. Write a handoff.</Prompt>
        <p>
          The agent looks at the state of the work and writes it down. You don't dictate anything.
        </p>
        <ContextCard
          title="Handoff: dark mode, half done"
          rows={[
            ['done', 'Colours for the home page and Settings. The switch works.'],
            ['left', 'The login page and the charts still use the light colours.'],
            [
              'state',
              <>
                Branch <code>dark-mode</code>. Two files changed and not committed yet. One test
                fails: <code>theme.test.ts</code>.
              </>,
            ],
            ['watch out', 'The charts take their colours from a separate file, not the theme.'],
          ]}
        />
        <p>If you already know who should continue, say so.</p>
        <Prompt>Write a handoff for Codex.</Prompt>
        <p>The handoff then shows who it is for.</p>
      </>
    ),
  },
  {
    id: 'continue',
    title: 'carry on in another agent',
    body: (
      <>
        <Steps>
          <Step title="Copy the prompt">
            <p>
              Find the handoff in the app and press <strong>Copy Prompt</strong>.
            </p>
          </Step>
          <Step title="Paste it into the other agent">
            <p>Or into a new chat with the same agent. Both work the same way.</p>
          </Step>
          <Step title="It picks up where the first one stopped">
            <Chat>
              <Say who="you">Start the to-do td_k3v7</Say>
              <Say who="agent">
                Picking this up. The home page and Settings are done. I'll fix the failing test
                first, then do the login page and the charts.
              </Say>
            </Chat>
          </Step>
        </Steps>
        <p>The to-do records which agent picked it up, so you can see who is on it.</p>
      </>
    ),
  },
  {
    id: 'where',
    title: 'same folder, or another computer?',
    body: (
      <>
        <p>
          Most of the time the next agent works in the same folder on the same computer. Then the
          half-finished changes are already there and nothing else is needed.
        </p>
        <p>
          If the next agent will work somewhere else, on your other computer or in another copy of
          the project, tell the first agent before it writes the handoff.
        </p>
        <Prompt>Write a handoff. The next agent will work on my other computer.</Prompt>
        <p>
          It then saves the unfinished work to its own branch, pushes it, and writes the branch
          name into the handoff. The next agent starts from that branch.
        </p>
        <Tip title="for two computers">
          <p>
            The other computer also has to see the handoff itself. For that, keep{' '}
            <Link to={guidePath('online-list')}>one list on all your computers</Link>.
          </p>
        </Tip>
      </>
    ),
  },
  {
    id: 'patterns',
    title: 'two ways to use this on purpose',
    body: (
      <>
        <h3>Plan with one, build with another</h3>
        <p>
          Use your strongest model to think the problem through and save detailed to-dos. Then let
          a faster or cheaper one work through them. The plan is the expensive part, and it only
          has to be made once.
        </p>
        <h3>Hand off to yourself</h3>
        <p>
          A handoff doesn't need a second agent. At the end of the day, ask for one and close the
          chat. In the morning, paste the prompt into a new chat. It reads better than scrolling
          back through yesterday.
        </p>
      </>
    ),
  },
]
