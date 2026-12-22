// Runs before the first paint, so a dark page never flashes light. It is a
// file and not inline because the Content-Security-Policy refuses inline
// scripts. src/theme.ts takes over once the page has loaded.
;(function () {
  var choice = null
  try {
    choice = localStorage.getItem('todo.theme')
  } catch {
    // private mode: follow the system
  }
  var dark = choice === 'dark' || (choice !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
})()
