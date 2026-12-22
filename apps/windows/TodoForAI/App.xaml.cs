using System;
using System.Linq;
using System.Threading;
using System.Windows;

namespace TodoForAI;

/// <summary>
/// To-do for AI for Windows: lives in the tray; the list opens in a window.
/// One copy per user: launching it again (Start menu, a second double
/// click) asks the running copy to show the list.
/// </summary>
public partial class App : Application
{
    const string MutexName = @"Local\TodoForAI.App";
    const string ShowListEvent = @"Local\TodoForAI.ShowList";

    Mutex? single;
    EventWaitHandle? showList;
    RegisteredWaitHandle? showListWait;
    TrayIcon? tray;

    protected override void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);

        single = new Mutex(initiallyOwned: true, MutexName, out var first);
        showList = new EventWaitHandle(false, EventResetMode.AutoReset, ShowListEvent);
        if (!first)
        {
            showList.Set();
            Shutdown();
            return;
        }
        showListWait = ThreadPool.RegisterWaitForSingleObject(showList,
            (_, _) => Dispatcher.BeginInvoke(new Action(AppWindows.ShowList)), null, Timeout.Infinite, executeOnlyOnce: false);

        tray = new TrayIcon();
        AppState.Shared.Start();

        // Launch arguments for testing (same as the Mac app's). --show-setup,
        // --show-settings and --quick-add come with build step 6.
        if (e.Args.Contains("--show-list", StringComparer.OrdinalIgnoreCase)) AppWindows.ShowList();
    }

    protected override void OnExit(ExitEventArgs e)
    {
        // Quit leaves the server running: agents keep using it (Mac Q4).
        AppState.Shared.Stop();
        tray?.Dispose();
        showListWait?.Unregister(null);
        showList?.Dispose();
        single?.Dispose();
        base.OnExit(e);
    }
}
