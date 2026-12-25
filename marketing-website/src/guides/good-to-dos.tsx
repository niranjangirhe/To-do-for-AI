import { Box } from '../HeroPicture'
import { Link } from '../Link'
import { guidePath } from '../routes'
import { Chat, ContextCard, Prompt, Say, Tip, type Section } from './parts'

export const sections: Section[] = [
  {
    id: 'test',
    title: 'the test: could a stranger do this?',
    body: (
      <>
        <p>
          The agent that picks up your to-do has never seen your chat. It doesn't know what you
          meant, what you already tried, or what you decided against. It only has what is written
          down.
        </p>
        <p>
          So a good to-do passes one test: a capable stranger could read it and start working,
          without asking you a single question.
        </p>
        <div className="compare">
          <div>
            <p className="pen">a reminder</p>
            <p className="list-row note">
              <Box />
              <span>Speed up the search page</span>
            </p>
            <p className="pen">the next agent asks</p>
            <p className="bubble">
              How fast should it be? Which part is slow? Am I allowed to change the database?
            </p>
          </div>
          <div>
            <p className="pen">a plan</p>
            <p className="list-row note note-full">
              <Box />
              <span>
                Speed up the search page
                <small>under 1 second, cache the results, no database changes</small>
              </span>
            </p>
            <p className="pen">the next agent starts</p>
            <p className="bubble">
              I'll cache the results as you decided, and measure until it loads in under a second.
            </p>
          </div>
        </div>
      </>
    ),
  },
  {
    id: 'when',
    title: 'save it the moment you decide',
    body: (
      <>
        <p>
          The best time to save a to-do is right after you and your agent have worked something
          out. Everything is still in the chat: the reasons, the dead ends, the file names. An
          hour later you would have to remember it. A week later you can't.
        </p>
        <p>
          The same goes for the end of a long session. Before you close the chat, ask what is
          worth keeping.
        </p>
        <Prompt>Before we stop: save anything we planned but didn't do as to-dos.</Prompt>
      </>
    ),
  },
  {
    id: 'who',
    title: 'let the agent write it',
    body: (
      <>
        <p>
          You don't write the plan. The agent was in the conversation, so it can write down in
          seconds what would take you ten minutes. Your part is to say what matters.
        </p>
        <Prompt>
          Save this as a to-do. Include what we decided and why, what we ruled out, the files
          involved, and how we'll know it's done.
        </Prompt>
        <p>
          You can keep it shorter. Connected agents already know what a good to-do needs, so
          “save this for later” is usually enough. Being specific helps most when the decision was
          hard to reach.
        </p>
      </>
    ),
  },
  {
    id: 'what',
    title: 'what a good to-do has inside',
    body: (
      <>
        <p>Six things. If one is missing, the next agent will guess or ask.</p>
        <ContextCard
          title="Speed up the search page"
          rows={[
            ['goal', 'Results in under 1 second. Today it takes about 4.'],
            ['decided', 'Cache results for 5 minutes. Most searches repeat, so this is enough.'],
            ['ruled out', 'A new search service. Too much to run for one page.'],
            [
              'files',
              <>
                <code>src/search/query.ts</code>, <code>src/search/cache.ts</code>
              </>,
            ],
            ['limits', 'No changes to the database tables before the release.'],
            ['done when', 'The 20 most common searches load in under 1 second, and the tests pass.'],
          ]}
        />
        <p>
          <strong>Ruled out</strong> is the one people forget. Without it, the next agent may
          spend an hour rediscovering the idea you already rejected, and then suggest it to you.
        </p>
        <p>
          <strong>Done when</strong> is the one that saves the most. An agent with a clear finish
          line stops at the right place and checks its own work.
        </p>
        <Tip>
          <p>
            Files are mentioned by their path, never pasted in. The to-do stays short, and the
            agent reads the current file when it starts, not an old copy.
          </p>
        </Tip>
      </>
    ),
  },
  {
    id: 'check',
    title: 'read it once before you close the chat',
    body: (
      <>
        <p>
          It takes half a minute. Open the to-do in the app and read the summary and the notes for
          the agent. You are looking for one thing: is anything in your head that isn't on the
          page?
        </p>
        <p>If so, say it while the agent still remembers the conversation.</p>
        <Chat>
          <Say who="you">Add to that to-do: it must also work for searches with no results.</Say>
          <Say who="agent">Added to td_4m9x, under “done when”.</Say>
        </Chat>
        <p>
          Nothing is overwritten. Every version of the notes is kept, and the app shows the
          earlier ones.
        </p>
      </>
    ),
  },
  {
    id: 'grow',
    title: 'keep adding as you learn',
    body: (
      <>
        <p>
          A plan doesn't have to be finished in one sitting. If an idea comes up again next week,
          in another chat or another agent, add to the same to-do. Don't start a second one.
        </p>
        <Prompt>Add what we just decided to the to-do about the search page.</Prompt>
        <p>
          The agent finds the to-do and adds the new part. After a few conversations it holds
          everything, and the agent that finally does the work starts with all of it.
        </p>
        <p>
          You don't have to check for doubles yourself. When an agent saves something close to an
          open to-do, To-do for AI points that out, and the agent updates the old one.
        </p>
      </>
    ),
  },
  {
    id: 'size',
    title: 'one to-do, one result',
    body: (
      <>
        <p>
          A to-do works best when it is one piece of work that one agent can finish in one go. If
          your plan has three parts that could each be done alone, save three to-dos.
        </p>
        <Prompt>
          Save this as three to-dos, one per part. Say in each summary which one comes first.
        </Prompt>
        <p>
          Small to-dos are easier to start, easier to check, and they don't stop halfway when a
          chat runs out. If one does stop halfway, that is what{' '}
          <Link to={guidePath('handoffs')}>a handoff</Link> is for.
        </p>
      </>
    ),
  },
]
