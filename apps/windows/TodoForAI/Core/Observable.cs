using System.Collections.Generic;
using System.Collections.ObjectModel;
using System.ComponentModel;
using System.Runtime.CompilerServices;

namespace TodoForAI.Core;

public abstract class Observable : INotifyPropertyChanged
{
    public event PropertyChangedEventHandler? PropertyChanged;

    protected bool Set<T>(ref T field, T value, [CallerMemberName] string name = "")
    {
        if (EqualityComparer<T>.Default.Equals(field, value)) return false;
        field = value;
        Raise(name);
        return true;
    }

    protected void Raise(string name) => PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(name));

    /// <summary>All properties may have changed.</summary>
    protected void RaiseAll() => PropertyChanged?.Invoke(this, new PropertyChangedEventArgs(null));
}

public static class Lists
{
    /// <summary>Makes `have` equal to `want` with few moves, so a list on
    /// screen keeps its selection, focus and scroll position. `pin` never
    /// moves itself, the others move around it: WPF makes a new row for one
    /// that moves, and the keyboard focus would be lost with the old one.</summary>
    public static void Sync<T>(ObservableCollection<T> have, IReadOnlyList<T> want, T? pin = null) where T : class
    {
        var keep = new HashSet<T>(want);
        for (var i = have.Count - 1; i >= 0; i--)
            if (!keep.Contains(have[i])) have.RemoveAt(i);
        for (var i = 0; i < want.Count; i++)
        {
            if (i < have.Count && ReferenceEquals(have[i], want[i])) continue;
            var at = -1;
            for (var j = i + 1; j < have.Count; j++)
                if (ReferenceEquals(have[j], want[i])) { at = j; break; }
            if (at < 0) have.Insert(i, want[i]);
            else if (!ReferenceEquals(want[i], pin)) have.Move(at, i);
            else for (; at > i; at--) have.Move(i, at);
        }
    }
}
