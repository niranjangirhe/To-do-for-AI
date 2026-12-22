using System;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using Microsoft.Win32;

namespace TodoForAI;

/// <summary>The app's own small settings, in HKCU\Software\To-do for AI
/// (the items and the server config live in the todo data folder).</summary>
public static class AppSettings
{
    const string Key = @"Software\To-do for AI";

    /// <summary>The setup window was closed once; it doesn't open by itself
    /// again.</summary>
    public static bool SetupShown
    {
        get
        {
            using var k = Registry.CurrentUser.OpenSubKey(Key);
            return k?.GetValue("SetupShown") is int v && v != 0;
        }
        set
        {
            using var k = Registry.CurrentUser.CreateSubKey(Key);
            k.SetValue("SetupShown", value ? 1 : 0, RegistryValueKind.DWord);
        }
    }

    public static void Remove() => Registry.CurrentUser.DeleteSubKeyTree(Key, throwOnMissingSubKey: false);
}

/// <summary>One check box per agent; shared by Settings and the setup
/// window. Rebuilt whenever AppState changes.</summary>
public sealed class AgentList : StackPanel
{
    readonly AppState state = AppState.Shared;

    public AgentList()
    {
        Loaded += (_, _) => { state.Changed += Build; Build(); };
        Unloaded += (_, _) => state.Changed -= Build;
    }

    void Build()
    {
        Children.Clear();
        var agents = state.Status?.Agents;
        if (agents == null)
        {
            Children.Add(new TextBlock { Text = "Checking…", Foreground = Brushes.Gray });
            return;
        }
        foreach (var a in agents)
        {
            var agent = a;
            var detail = agent.Problem
                ?? (!agent.Installed && !agent.Configured ? "Not installed" : agent.ConfigPath);
            var box = new CheckBox
            {
                IsChecked = agent.Configured,
                IsEnabled = !state.Busy && (agent.Installed || agent.Configured),
                Margin = new Thickness(0, 0, 0, 10),
                VerticalContentAlignment = VerticalAlignment.Top,
                Content = new StackPanel
                {
                    Children =
                    {
                        new TextBlock { Text = agent.Name },
                        new TextBlock
                        {
                            Text = detail,
                            FontSize = 12,
                            TextWrapping = TextWrapping.Wrap,
                            Foreground = agent.Problem != null ? Brushes.DarkOrange : Brushes.Gray,
                        },
                    },
                },
            };
            box.Click += async (_, _) => await state.SetAgent(agent, box.IsChecked == true);
            Children.Add(box);
        }
    }
}

/// <summary>The last action's error or message, under a window's content.</summary>
public sealed class ResultLine : TextBlock
{
    readonly AppState state = AppState.Shared;

    public ResultLine()
    {
        TextWrapping = TextWrapping.Wrap;
        Margin = new Thickness(0, 8, 0, 0);
        Loaded += (_, _) => { state.Changed += Update; Update(); };
        Unloaded += (_, _) => state.Changed -= Update;
    }

    void Update()
    {
        if (state.LastError is { } e)
        {
            Text = "⚠ " + e;
            Foreground = Brushes.DarkOrange;
            Visibility = Visibility.Visible;
        }
        else if (state.Message is { } m)
        {
            Text = "✓ " + m;
            Foreground = Brushes.SeaGreen;
            Visibility = Visibility.Visible;
        }
        else
        {
            Visibility = Visibility.Collapsed;
        }
    }
}
