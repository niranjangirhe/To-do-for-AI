using System;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;
using Microsoft.Win32;
using TodoForAI.Core;
using Windows.Data.Xml.Dom;
using Windows.UI.Notifications;

namespace TodoForAI;

/// <summary>
/// Windows notifications with a reply box, for an app without a package:
/// two keys in the user's registry say what the app is called and which
/// program to start when a notification is used while the app isn't running
/// (it is started with -ToastActivated); while it runs, Windows calls the
/// COM object registered here. Where any of it fails, the tray icon shows a
/// plain balloon instead, which opens the to-do.
/// </summary>
sealed class Notifications : IDisposable
{
    /// <summary>What Windows starts the app with for a notification.</summary>
    public const string LaunchArgument = "-ToastActivated";

    /// <summary>What Velopack calls the installed app (its shortcuts have
    /// the same).</summary>
    const string InstalledId = "velopack.TodoForAI";

    const string Group = "ask";
    readonly string appId;
    readonly uint cookie;
    readonly ToastNotifier notifier;

    /// <summary>Raised on any thread: the arguments and what was typed.</summary>
    static event Action<string, string>? Used;
    readonly Action<string, string> used;

    Notifications(string appId, Action<string, string> used)
    {
        this.appId = appId;
        this.used = used;
        // Listen first: when Windows started the app for a notification, it
        // hands over the answer the moment the class below is registered.
        Used += used;
        try
        {
            var clsid = Clsid(appId);
            Register(appId, clsid);
            Marshal.ThrowExceptionForHR(CoRegisterClassObject(ref clsid, new Factory(), 4 /* CLSCTX_LOCAL_SERVER */, 1 /* REGCLS_MULTIPLEUSE */, out cookie));
            notifier = ToastNotificationManager.CreateToastNotifier(appId);
        }
        catch
        {
            Used -= used;
            throw;
        }
    }

    /// <summary>Null when Windows won't have it.</summary>
    public static Notifications? Start(string appId, Action<string, string> used)
    {
        try { return new Notifications(appId, used); }
        catch (Exception e)
        {
            Updater.Log("notifications: " + e);
            return null;
        }
    }

    /// <summary>False when it can't be shown this way; true also when the
    /// user turned the app's notifications off in Windows.</summary>
    public bool Ask(Ask ask) => Show(ToastText.Question(ask), ask.Key, TimeSpan.FromDays(3));

    public void Answered(string itemId, string title) => Show(ToastText.Answered(itemId, title), itemId, TimeSpan.FromMinutes(10));

    bool Show(string xml, string tag, TimeSpan keep)
    {
        try
        {
            var doc = new XmlDocument();
            doc.LoadXml(xml);
            notifier.Show(new ToastNotification(doc) { Tag = Tag(tag), Group = Group, ExpirationTime = DateTimeOffset.Now + keep });
            return true;
        }
        catch (Exception e)
        {
            Updater.Log("notification: " + e.Message);
            return false;
        }
    }

    /// <summary>Takes it back: the question (or the to-do) no longer needs
    /// the user. By Ask.Key.</summary>
    public void Remove(string key)
    {
        try { ToastNotificationManager.History.Remove(Tag(key), Group, appId); }
        catch (Exception) { } // there was none
    }

    /// <summary>After a start: takes back those answered elsewhere while the
    /// app wasn't running.</summary>
    public void KeepOnly(System.Collections.Generic.IEnumerable<string> keys)
    {
        var keep = keys.Select(Tag).ToHashSet();
        try
        {
            foreach (var t in ToastNotificationManager.History.GetHistory(appId))
                if (t.Group == Group && !keep.Contains(t.Tag)) ToastNotificationManager.History.Remove(t.Tag, Group, appId);
        }
        catch (Exception) { }
    }

    /// <summary>Windows takes up to 64 characters.</summary>
    static string Tag(string itemId) => itemId.Length > 64 ? itemId[..64] : itemId;

    public void Dispose()
    {
        Used -= used;
        CoRevokeClassObject(cookie);
        // A test copy leaves nothing behind; the installed app has to be
        // found again after it quit.
        if (AppState.SideBySide) Unregister(appId);
    }

    // Registration

    const string Classes = @"Software\Classes\";

    /// <summary>One per app identity, so a test copy never answers for the
    /// installed app. Made from the app's old name, so the ID stays the same.</summary>
    static Guid Clsid(string appId) => new(SHA256.HashData(Encoding.UTF8.GetBytes("To-do for AI notifications " + appId)).AsSpan(0, 16));

    static void Register(string appId, Guid clsid)
    {
        using (var k = Registry.CurrentUser.CreateSubKey(Classes + @"CLSID\" + clsid.ToString("B") + @"\LocalServer32"))
            k.SetValue(null, $"\"{Environment.ProcessPath}\" {LaunchArgument}");
        using (var k = Registry.CurrentUser.CreateSubKey(Classes + @"AppUserModelId\" + appId))
        {
            k.SetValue("DisplayName", "Fetchup");
            k.SetValue("IconBackgroundColor", "FFDDDDDD");
            k.SetValue("CustomActivator", clsid.ToString("B"));
            var icon = Path.Combine(AppContext.BaseDirectory, "NotificationIcon.png");
            if (File.Exists(icon)) k.SetValue("IconUri", icon);
        }
    }

    static void Unregister(string appId)
    {
        try { ToastNotificationManager.History.Clear(appId); } catch (Exception) { }
        Registry.CurrentUser.DeleteSubKeyTree(Classes + @"CLSID\" + Clsid(appId).ToString("B"), throwOnMissingSubKey: false);
        Registry.CurrentUser.DeleteSubKeyTree(Classes + @"AppUserModelId\" + appId, throwOnMissingSubKey: false);
    }

    /// <summary>For uninstalling: removes the installed app's keys.</summary>
    public static void Unregister() => Unregister(InstalledId);

    // COM

    [DllImport("ole32.dll")]
    static extern int CoRegisterClassObject(ref Guid clsid, [MarshalAs(UnmanagedType.IUnknown)] object factory, uint context, uint flags, out uint cookie);
    [DllImport("ole32.dll")] static extern int CoRevokeClassObject(uint cookie);

    [ComImport, Guid("00000001-0000-0000-C000-000000000046"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
    interface IClassFactory
    {
        [PreserveSig] int CreateInstance(IntPtr outer, ref Guid iid, out IntPtr created);
        [PreserveSig] int LockServer([MarshalAs(UnmanagedType.Bool)] bool locked);
    }

    [StructLayout(LayoutKind.Sequential)]
    public struct UserInput
    {
        [MarshalAs(UnmanagedType.LPWStr)] public string Key;
        [MarshalAs(UnmanagedType.LPWStr)] public string Value;
    }

    [ComImport, Guid("53E31837-6600-4A81-9395-75CFFE746F94"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown), ComVisible(true)]
    public interface INotificationActivationCallback
    {
        void Activate([MarshalAs(UnmanagedType.LPWStr)] string appUserModelId, [MarshalAs(UnmanagedType.LPWStr)] string invokedArgs,
            [MarshalAs(UnmanagedType.LPArray, SizeParamIndex = 3)] UserInput[]? data, uint count);
    }

    [ComVisible(true), ClassInterface(ClassInterfaceType.None)]
    public sealed class Activator : INotificationActivationCallback
    {
        public void Activate(string appUserModelId, string invokedArgs, UserInput[]? data, uint count) =>
            Used?.Invoke(invokedArgs ?? "", (data ?? []).FirstOrDefault(d => d.Key == ToastText.AnswerBox).Value ?? "");
    }

    [ComVisible(true), ClassInterface(ClassInterfaceType.None)]
    sealed class Factory : IClassFactory
    {
        static readonly Guid Unknown = new("00000000-0000-0000-C000-000000000046");

        public int CreateInstance(IntPtr outer, ref Guid iid, out IntPtr created)
        {
            created = IntPtr.Zero;
            if (outer != IntPtr.Zero) return unchecked((int)0x80040110); // CLASS_E_NOAGGREGATION
            if (iid != typeof(INotificationActivationCallback).GUID && iid != Unknown) return unchecked((int)0x80004002); // E_NOINTERFACE
            created = Marshal.GetComInterfaceForObject(new Activator(), typeof(INotificationActivationCallback));
            return 0;
        }

        public int LockServer(bool locked) => 0;
    }
}
