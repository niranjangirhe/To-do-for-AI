import { Check, Checks, Shot, Step, Steps, Tip, type Section } from './parts'

export const sections: Section[] = [
  {
    id: 'how',
    title: 'how it works',
    body: (
      <>
        <p>
          Normally your list lives on one computer. To use it on a second one, you move it to an
          online database that you own. Every computer then uses the same list, and a to-do you save
          on your Mac is on your Windows PC a moment later.
        </p>
        <p>
          There is no To-do for AI account and no To-do for AI cloud. The database is yours, with
          a provider you choose, and the apps talk to it directly.
        </p>
      </>
    ),
  },
  {
    id: 'need',
    title: 'what you need',
    body: (
      <>
        <Checks>
          <Check>
            A Postgres database online. Neon and Supabase are two providers that work well. Any
            Postgres you can reach over the internet works, including one you host yourself.
          </Check>
          <Check>Its address, also called a connection string. Your provider shows it.</Check>
          <Check>To-do for AI installed on each computer.</Check>
        </Checks>
        <Tip title="on Supabase">
          <p>
            Copy the <strong>Session pooler</strong> address. The direct address only works on
            some networks, and the transaction pooler doesn't deliver live changes.
          </p>
        </Tip>
      </>
    ),
  },
  {
    id: 'first',
    title: 'set it up on your first computer',
    body: (
      <>
        <Steps>
          <Step title="Open Settings › Your List">
            <p>
              Choose <strong>Online, for all your devices</strong>.
            </p>
          </Step>
          <Step title="Paste the address">
            <p>Paste the whole address your provider gave you, password included.</p>
          </Step>
          <Step title="Press Test Connection">
            <p>This changes nothing. It only checks that the database can be reached.</p>
          </Step>
          <Step title="Press Use This List…">
            <p>
              The app asks whether to bring your to-dos along. Say yes, and everything on this
              computer is copied to the online list.
            </p>
          </Step>
        </Steps>
        <Shot
          file="mac-your-list.webp"
          width={940}
          height={480}
          alt="The Your List page in Settings, with a choice between keeping the list only on this Mac and using an online database."
          caption="Settings › Your List"
        />
      </>
    ),
  },
  {
    id: 'others',
    title: 'add your other computers',
    body: (
      <>
        <p>
          Do the same four steps on each one, with the same address. If that computer already has
          to-dos of its own, you can bring those along too. Only to-dos that aren't in the online
          list yet are copied, so nothing appears twice.
        </p>
        <p>
          Your agents need nothing new. They are connected to the app on each computer, and the
          app now reads the online list.
        </p>
      </>
    ),
  },
  {
    id: 'know',
    title: 'good to know',
    body: (
      <>
        <dl className="defs">
          <div>
            <dt>It works offline too</dt>
            <dd>
              Each computer keeps a copy of the online list, so it is fast and works without a
              connection. What you change is sent once you are online again. A computer needs the
              internet only the first time, to get its copy.
            </dd>
          </div>
          <div>
            <dt>Two computers can change the same to-do</dt>
            <dd>
              Different changes are both kept. If both change the same thing, the change that gets
              online later counts. If one deletes a to-do that the other changed, the app offers to
              restore it.
            </dd>
          </div>
          <div>
            <dt>Switching never deletes anything</dt>
            <dd>
              The list on your computer stays where it is. To go back, choose{' '}
              <strong>Only on this Mac</strong> or <strong>this PC</strong> in the same place.
            </dd>
          </div>
          <div>
            <dt>Copying happens once</dt>
            <dd>
              Bringing to-dos along is a one-time copy. It doesn't keep two lists in step
              afterwards.
            </dd>
          </div>
          <div>
            <dt>Changes show up by themselves</dt>
            <dd>
              While you use the list, changes from your other computers appear live. Some
              databases go to sleep after a few quiet minutes. Then you see what changed when you
              come back to the list.
            </dd>
          </div>
          <div>
            <dt>The connection is always encrypted</dt>
            <dd>The address, with its password, is kept in a file only you can read.</dd>
          </div>
          <div>
            <dt>It is for one person</dt>
            <dd>
              Anyone who has the address can read and change the whole list. Use it for your own
              computers, and don't share the address. Lists for teams are not there yet.
            </dd>
          </div>
        </dl>
      </>
    ),
  },
  {
    id: 'terminal',
    title: 'the same from a terminal',
    body: (
      <>
        <p>
          Everything above also works with the <code>todo</code> command. It reads the address
          from standard input, so the password doesn't end up in your shell's history.
        </p>
        <pre className="code">
          <code>
            {'todo config test database online --stdin   # changes nothing\n'}
            {'todo config set database online --stdin    # tests, saves, restarts\n'}
            {'todo copy --from local --dry-run           # what would be copied\n'}
            {'todo copy --from local\n'}
            {'todo sync                                  # sync right away\n'}
            {'todo config set database local             # back to this computer'}
          </code>
        </pre>
      </>
    ),
  },
]
