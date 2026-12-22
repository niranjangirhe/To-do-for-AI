using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;

namespace TodoForAI.Core;

public enum ForWhom { Me, Agent, Other }

/// <summary>`Id` "" is "No project".</summary>
public sealed record ProjectChoice(string Id, string Name)
{
    public override string ToString() => Name;
}

/// <summary>
/// The fields of New to-do, Quick add and Edit. What was typed stays when
/// saving fails; an edit sends only what the user changed, so an agent's
/// change to another field in the meantime isn't undone.
/// </summary>
public sealed class FormModel : Observable
{
    readonly TodoStore store;
    /// <summary>The item as it was when the form opened; null for a new one.</summary>
    readonly Item? original;
    readonly string firstFor = "";
    int contextVersion;

    public bool IsNew => original == null;
    public string Heading => IsNew ? "New to-do" : "Edit to-do";
    public string SaveLabel => IsNew ? "Add" : "Save";
    /// <summary>Who has it open: shown when an agent is on it.</summary>
    public bool AgentIsWorking => original?.Status is "in_progress" or "picked_up";

    public FormModel(TodoStore store, string? projectId = null)
    {
        this.store = store;
        projects = Choices(null);
        project = projects.FirstOrDefault(p => p.Id == projectId) ?? projects[0];
    }

    public FormModel(TodoStore store, Item item)
    {
        this.store = store;
        original = item;
        title = item.Title;
        summary = item.Summary ?? "";
        notes = item.Notes ?? "";
        context = item.Context ?? "";
        contextVersion = item.ContextVersion;
        priority = item.Priority;
        tags = string.Join(", ", item.Tags ?? []);
        var name = Wording.ForName(item.For, store.Me);
        forWhom = name == null ? ForWhom.Agent : name == "Me" ? ForWhom.Me : ForWhom.Other;
        otherName = forWhom == ForWhom.Other ? item.For! : "";
        firstFor = ForValue;
        projects = Choices(item.Project);
        project = projects.First(p => p.Id == (item.Project?.Id ?? ""));
        showDetails = true;
    }

    List<ProjectChoice> Choices(Project? current)
    {
        var list = new List<ProjectChoice> { new("", "No project") };
        list.AddRange(store.Projects.Select(p => new ProjectChoice(p.Id, p.Name)));
        // A project made after the list was loaded.
        if (current != null && list.All(p => p.Id != current.Id)) list.Add(new(current.Id, current.Name));
        return list;
    }

    // Fields

    string title = "", summary = "", notes = "", context = "", tags = "", otherName = "", priority = "normal";
    ForWhom forWhom = ForWhom.Agent;
    List<ProjectChoice> projects;
    ProjectChoice project;
    bool showDetails, busy;

    public string Title { get => title; set { if (Set(ref title, value)) { TitleError = ""; Raise(nameof(CanSave)); } } }
    public string Summary { get => summary; set { if (Set(ref summary, value)) { SummaryError = ""; Raise(nameof(SummaryLeft)); } } }
    public string Notes { get => notes; set { if (Set(ref notes, value)) NotesError = ""; } }
    public string Context { get => context; set { if (Set(ref context, value)) ContextError = ""; } }
    public string Tags { get => tags; set { if (Set(ref tags, value)) TagsError = ""; } }
    public string OtherName { get => otherName; set { if (Set(ref otherName, value)) { ForError = ""; Raise(nameof(ForLabel)); Raise(nameof(CanSave)); } } }

    /// <summary>Shown when little is left: "20 characters left".</summary>
    public string SummaryLeft
    {
        get
        {
            var left = Limits.Summary - summary.Length;
            return left > 60 ? "" : left == 1 ? "1 character left" : $"{left} characters left";
        }
    }

    public string Priority
    {
        get => priority;
        set
        {
            if (!Set(ref priority, value)) return;
            Raise(nameof(IsLow)); Raise(nameof(IsNormal)); Raise(nameof(IsHigh));
        }
    }

    // One property per radio button; only the one being turned on sets it.
    public bool IsLow { get => priority == "low"; set { if (value) Priority = "low"; } }
    public bool IsNormal { get => priority is not ("low" or "high"); set { if (value) Priority = "normal"; } }
    public bool IsHigh { get => priority == "high"; set { if (value) Priority = "high"; } }

    public ForWhom ForWhom
    {
        get => forWhom;
        set
        {
            if (!Set(ref forWhom, value)) return;
            ForError = "";
            Raise(nameof(IsMe)); Raise(nameof(IsAgent)); Raise(nameof(IsOther)); Raise(nameof(ForLabel)); Raise(nameof(CanSave));
        }
    }

    public bool IsMe { get => forWhom == ForWhom.Me; set { if (value) ForWhom = ForWhom.Me; } }
    public bool IsAgent { get => forWhom == ForWhom.Agent; set { if (value) ForWhom = ForWhom.Agent; } }
    public bool IsOther { get => forWhom == ForWhom.Other; set { if (value) ForWhom = ForWhom.Other; } }

    /// <summary>Quick add's button.</summary>
    public string ForLabel => forWhom switch
    {
        ForWhom.Me => "For: me",
        ForWhom.Agent => "For: an agent",
        _ => otherName.Trim().Length > 0 ? "For: " + otherName.Trim() : "For: someone else",
    };

    public IReadOnlyList<ProjectChoice> Projects => projects;

    public ProjectChoice Project
    {
        get => project;
        // A combo box sets null while its items change.
        set { if (value != null) Set(ref project, value); }
    }

    /// <summary>The projects may load after Quick add opened.</summary>
    public void RefreshProjects()
    {
        var now = Choices(original?.Project);
        if (now.SequenceEqual(projects)) return;
        projects = now;
        project = now.FirstOrDefault(p => p.Id == project.Id) ?? now[0];
        Raise(nameof(Projects)); Raise(nameof(Project));
    }

    public bool ShowDetails { get => showDetails; set => Set(ref showDetails, value); }

    // Errors, each under its field

    string titleError = "", summaryError = "", notesError = "", contextError = "", tagsError = "", forError = "", error = "";
    public string TitleError { get => titleError; private set => Set(ref titleError, value); }
    public string SummaryError { get => summaryError; private set => Set(ref summaryError, value); }
    public string NotesError { get => notesError; private set => Set(ref notesError, value); }
    public string ContextError { get => contextError; private set => Set(ref contextError, value); }
    public string TagsError { get => tagsError; private set => Set(ref tagsError, value); }
    public string ForError { get => forError; private set => Set(ref forError, value); }
    public string Error { get => error; private set => Set(ref error, value); }

    public bool Busy { get => busy; private set { if (Set(ref busy, value)) Raise(nameof(CanSave)); } }
    public bool CanSave => !busy && title.Trim().Length > 0 && (forWhom != ForWhom.Other || otherName.Trim().Length > 0);

    /// <summary>Something would be lost by closing.</summary>
    public bool HasChanges => IsNew
        ? (title + summary + notes + context + tags).Trim().Length > 0
        : Changes().Count > 0 || ContextChanged;

    /// <summary>Text boxes end lines with \r\n, the server's text with \n.</summary>
    static string Lines(string s) => s.ReplaceLineEndings("\n");

    bool ContextChanged => Lines(context) != Lines(original?.Context ?? "");

    string ForValue => forWhom switch { ForWhom.Me => store.Me, ForWhom.Other => otherName.Trim(), _ => "" };

    List<string> TagList => tags.Split([',', '\n', ';']).Select(t => t.Trim().TrimStart('#').ToLowerInvariant()).Where(t => t.Length > 0).Distinct().ToList();

    Dictionary<string, object?> Changes()
    {
        var o = original;
        var f = new Dictionary<string, object?>();
        if (title.Trim() != (o?.Title ?? "")) f["title"] = title.Trim();
        if (Lines(summary).Trim() != Lines(o?.Summary ?? "")) f["summary"] = Lines(summary).Trim();
        if (Lines(notes) != Lines(o?.Notes ?? "")) f["notes"] = Lines(notes);
        if (priority != (o?.Priority ?? "normal")) f["priority"] = priority;
        if (ForValue != firstFor) f["for"] = ForValue;
        if (project.Id != (o?.Project?.Id ?? "")) f["project_id"] = project.Id;
        if (!TagList.Order().SequenceEqual((o?.Tags ?? []).Order())) f["tags"] = TagList;
        return f;
    }

    /// <summary>The last save failed because no server answered.</summary>
    public bool Unreachable { get; private set; }

    /// <summary>Null, with the errors set, when it wasn't saved.</summary>
    public async Task<Item?> Save()
    {
        if (!CanSave) return null;
        Unreachable = false;
        TitleError = SummaryError = NotesError = ContextError = TagsError = ForError = Error = "";
        // Before the first load the app doesn't know the user's name, and
        // would file a to-do for them as one for any agent.
        if (forWhom == ForWhom.Me && store.Me.Length == 0 && store.Client is { })
        {
            await store.Refresh();
            if (store.Me.Length == 0) { Unreachable = store.State == StoreState.Unreachable; Error = store.Problem ?? "The list isn't connected yet. Try again in a moment."; return null; }
        }
        Busy = true;
        try
        {
            var fields = Changes();
            if (IsNew)
            {
                if (context.Trim().Length > 0) fields["context"] = Lines(context);
                return await store.Create(fields);
            }
            var id = original!.Id;
            Item? saved = null;
            if (ContextChanged)
            {
                var mine = Lines(context);
                // The server has no check for this, so look first.
                var now = await store.Client!.GetItem(id);
                if (now.ContextVersion != contextVersion && Lines(now.Context ?? "") != mine)
                {
                    contextVersion = now.ContextVersion;
                    ContextError = "Someone changed these notes while you were editing. Save again to replace theirs with yours.";
                    return null;
                }
                if (Lines(now.Context ?? "") != mine) saved = await store.ReplaceContext(id, mine);
            }
            if (fields.Count > 0) saved = await store.Update(id, fields);
            return saved ?? original;
        }
        catch (ApiException e)
        {
            Show(e);
            return null;
        }
        finally
        {
            Busy = false;
        }
    }

    void Show(ApiException e)
    {
        var text = Sentence(e.Message);
        Unreachable = e.Kind == ApiFailure.Unreachable;
        switch (e.Field)
        {
            case "title": TitleError = text; break;
            case "summary": SummaryError = text; ShowDetails = true; break;
            case "notes": NotesError = text; ShowDetails = true; break;
            case "context": ContextError = text; ShowDetails = true; break;
            case "tags" or "tag": TagsError = text; ShowDetails = true; break;
            case "for": ForError = text; break;
            default: Error = e.Kind == ApiFailure.Unreachable ? text + " Nothing you typed is lost." : text; break;
        }
    }

    /// <summary>The server's messages start in lower case after a field name.</summary>
    public static string Sentence(string s)
    {
        s = s.Trim();
        if (s.Length == 0) return "Something went wrong.";
        s = s.Split(' ')[0] is "is" or "can't" or "must" or "would" ? "This " + s : char.ToUpperInvariant(s[0]) + s[1..];
        return s[^1] is '.' or '!' or '?' ? s : s + ".";
    }
}
