using System;
using System.Collections.Generic;
using System.Linq;
using System.Xml;
using System.Xml.Linq;

namespace TodoForAI.Core;

/// <summary>What a click or button in a notification asks for.</summary>
public sealed record ToastCommand(string Action, string ItemId, string? QuestionId = null);

/// <summary>The notifications as Windows reads them (its toast XML), and the
/// arguments they come back with.</summary>
public static class ToastText
{
    public const string AnswerBox = "answer";

    /// <summary>An agent is asking: a box and Send, as in the design. A click
    /// anywhere else opens the to-do.</summary>
    public static string Question(Ask ask) => new XElement("toast",
        new XAttribute("launch", Arguments("open", ask.ItemId)),
        Words(ask.Heading, ask.Question.Length == 0 ? ask.Title : ask.ShortTitle, ask.Question),
        new XElement("actions",
            new XElement("input", new XAttribute("id", AnswerBox), new XAttribute("type", "text"), new XAttribute("placeHolderContent", "Write an answer")),
            new XElement("action", new XAttribute("content", "Send"), new XAttribute("arguments", Arguments("reply", ask.ItemId, ask.QuestionId)),
                new XAttribute("hint-inputId", AnswerBox), new XAttribute("activationType", "foreground")))).ToString(SaveOptions.DisableFormatting);

    /// <summary>After Send, quietly.</summary>
    public static string Answered(string itemId, string title) => new XElement("toast",
        new XAttribute("launch", Arguments("open", itemId)),
        Words("Answer saved for the agent", title),
        new XElement("actions",
            new XElement("action", new XAttribute("content", "Copy prompt"), new XAttribute("arguments", Arguments("copy", itemId)),
                new XAttribute("activationType", "foreground"))),
        new XElement("audio", new XAttribute("silent", "true"))).ToString(SaveOptions.DisableFormatting);

    static XElement Words(string heading, string title, string question = "") => new("visual",
        new XElement("binding", new XAttribute("template", "ToastGeneric"),
            new XElement("text", Clean(heading, 120)),
            new XElement("text", Clean(title, 200)),
            question.Length == 0 ? null : new XElement("text", Clean(question, 400))));

    /// <summary>Agents write these: no characters XML refuses, and not more
    /// than Windows takes.</summary>
    static string Clean(string s, int max)
    {
        s = new string(s.Where((c, i) => XmlConvert.IsXmlChar(c)
            || (char.IsHighSurrogate(c) && i + 1 < s.Length && char.IsLowSurrogate(s[i + 1]))
            || (char.IsLowSurrogate(c) && i > 0 && char.IsHighSurrogate(s[i - 1]))).ToArray());
        if (s.Length <= max) return s;
        return s[..(char.IsHighSurrogate(s[max - 2]) ? max - 2 : max - 1)] + "…";
    }

    /// <summary>A reply names the question it answers, so it can't go to
    /// another one of the same to-do.</summary>
    static string Arguments(string action, string id, string? questionId = null) =>
        $"action={action}&item={Uri.EscapeDataString(id)}" + (questionId == null ? "" : "&question=" + Uri.EscapeDataString(questionId));

    /// <summary>Null for anything this app didn't write.</summary>
    public static ToastCommand? Parse(string arguments)
    {
        var parts = new Dictionary<string, string>();
        foreach (var pair in arguments.Split('&'))
            if (pair.Split('=', 2) is [var name, var value]) parts[name] = Uri.UnescapeDataString(value);
        return parts.GetValueOrDefault("action") is "open" or "reply" or "copy" && parts.GetValueOrDefault("item") is { Length: > 0 } id
            ? new ToastCommand(parts["action"], id, parts.GetValueOrDefault("question") is { Length: > 0 } q ? q : null) : null;
    }
}
