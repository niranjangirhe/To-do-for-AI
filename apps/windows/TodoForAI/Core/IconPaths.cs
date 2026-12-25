namespace TodoForAI.Core;

/// <summary>The design's icons: outlines on a 24 by 24 grid, drawn with a
/// round pen.</summary>
public static class IconPaths
{
    public static string Of(Icon icon) => icon switch
    {
        Icon.Overview => "M4 7 L5.5 8.5 L8 6 M4 15 L5.5 16.5 L8 14 M12 7.5 H20 M12 15.5 H20",
        Icon.Ask => "M12 21 A9 9 0 1 0 4 16 L3 21 L8 20 A9 9 0 0 0 12 21 M12 8 V13 M12 16 H12.01",
        Icon.Running => "M12 3 A9 9 0 1 0 12 21 A9 9 0 0 0 12 3 M10 8.5 L15.5 12 L10 15.5 Z",
        Icon.Ready => "M12 3 A9 9 0 1 0 12 21 A9 9 0 0 0 12 3",
        Icon.Done => "M12 3 A9 9 0 1 0 12 21 A9 9 0 0 0 12 3 M8 12.5 L11 15.5 L16 9.5",
        Icon.Folder => "M3 6 H9 L11 8 H21 V19 H3 Z",
        Icon.Settings => "M12 9 A3 3 0 1 0 12 15 A3 3 0 0 0 12 9 M12 3 V6 M12 18 V21 M3 12 H6 M18 12 H21 M5.6 5.6 L7.7 7.7 M16.3 16.3 L18.4 18.4 M5.6 18.4 L7.7 16.3 M16.3 7.7 L18.4 5.6",
        Icon.Search => "M11 4 A7 7 0 1 0 11 18 A7 7 0 0 0 11 4 M20 20 L16 16",
        Icon.Plus => "M12 5 V19 M5 12 H19",
        Icon.Copy => "M9 9 H19 V20 H9 Z M15 9 V4 H5 V15 H9",
        Icon.Check => "M5 12.5 L9.5 17 L19 7.5",
        Icon.Edit => "M4 20 L5 16 L16 5 L19 8 L8 19 Z M14 7 L17 10",
        Icon.More => "M5 12 H5.01 M12 12 H12.01 M19 12 H19.01",
        Icon.Menu => "M4 7 H20 M4 12 H20 M4 17 H20",
        Icon.Back => "M19 12 H5 M11 6 L5 12 L11 18",
        Icon.Close => "M6 6 L18 18 M18 6 L6 18",
        Icon.Minimize => "M5 12 H19",
        Icon.Maximize => "M6 6 H18 V18 H6 Z",
        Icon.Restore => "M5 9 H15 V19 H5 Z M9 9 V5 H19 V15 H15",
        Icon.Down => "M6 9 L12 15 L18 9",
        Icon.Info => "M12 3 A9 9 0 1 0 12 21 A9 9 0 0 0 12 3 M12 11 V16 M12 8 H12.01",
        Icon.Alert => "M12 4 L21 19.5 H3 Z M12 10 V14 M12 16.8 H12.01",
        Icon.Offline => "M4 4 L20 20 M6 11.5 A9 9 0 0 1 10 9.4 M14.5 9.6 A9 9 0 0 1 18 11.5 M9 15 A4.5 4.5 0 0 1 12.5 13.8 M12 18.5 H12.01",
        Icon.Trash => "M4 7 H20 M9 7 V4 H15 V7 M6 7 L7 20 H17 L18 7 M10 11 V16 M14 11 V16",
        Icon.Clock => "M12 3 A9 9 0 1 0 12 21 A9 9 0 0 0 12 3 M12 7 V12 L15.5 14",
        Icon.Browser => "M14 4 H20 V10 M20 4 L11 13 M18 14 V20 H4 V6 H10",
        _ => "",
    };
}
