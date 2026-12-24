#!/usr/bin/env python3
"""Makes the disk image that people download: the app, an arrow and the
Applications folder.

    scripts/make-dmg.py <app> <volume name> <out.dmg>

How the window looks is in the .DS_Store of the volume. It is written here
directly, because asking the Finder to do it (AppleScript) needs a screen and
permissions, which CI doesn't reliably have. Uses only what macOS and the
Command Line Tools bring.
"""
import ctypes, os, plistlib, shutil, struct, subprocess, sys, tempfile, time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
WINDOW = (640, 400)  # the size of the background
ICON_SIZE = 128
APP_AT, APPLICATIONS_AT = (170, 180), (470, 180)  # the icons' centres


def run(*args):
    return subprocess.run([str(a) for a in args], check=True, stdout=subprocess.PIPE).stdout


def alias(path):
    """The Finder's reference to a file, which its window settings use for
    the background picture (an Alias Manager record)."""
    cs = ctypes.CDLL("/System/Library/Frameworks/CoreServices.framework/CoreServices")
    handle = ctypes.c_void_p()
    is_dir = ctypes.c_ubyte()
    err = cs.FSNewAliasFromPath(None, os.fsencode(str(path)), 0, ctypes.byref(handle), ctypes.byref(is_dir))
    if err or not handle:
        raise OSError(f"couldn't make an alias of {path}: {err}")
    cs.GetAliasSize.argtypes = [ctypes.c_void_p]
    cs.GetAliasSize.restype = ctypes.c_long
    size = cs.GetAliasSize(handle)
    data = ctypes.cast(handle, ctypes.POINTER(ctypes.c_void_p))[0]
    return ctypes.string_at(data, size)


def record(name, code, kind, value):
    data = {"blob": lambda v: struct.pack(">I", len(v)) + v, "long": lambda v: struct.pack(">I", v)}[kind](value)
    return struct.pack(">I", len(name)) + name.encode("utf-16-be") + code + kind.encode() + data


def place(x, y):
    return struct.pack(">IIIHH", x, y, 0xFFFFFFFF, 0xFFFF, 0)


def ds_store(records):
    """A .DS_Store with these records, which must be in order. They sit in
    one leaf of a B-tree, in a file laid out by a buddy allocator."""
    leaf = struct.pack(">II", 0, len(records)) + b"".join(records)
    page = 0x1000
    assert len(leaf) <= page, "too much for one page"
    # Blocks: 0 the allocator's own list, 1 the tree's header, 2 the leaf.
    # An address is the offset with log2 of the size in its low 5 bits;
    # offsets don't count the file's first 4 bytes.
    root_at, header_at, leaf_at = 0x800, 0x20, 0x1000
    header = struct.pack(">IIIII", 2, 0, len(records), 1, page)
    blocks = [root_at | 11, header_at | 5, leaf_at | 12]
    root = struct.pack(">II", len(blocks), 0) + struct.pack(">256I", *(blocks + [0] * (256 - len(blocks))))
    root += struct.pack(">I", 1) + b"\x04DSDB" + struct.pack(">I", 1)
    # What is free below 2 GB, by size: the rest of the first pages, then
    # one block of each size above.
    free = {n: [] for n in range(32)}
    for n in range(6, 11):
        free[n] = [1 << n]
    for n in range(13, 31):
        free[n] = [1 << n]
    for n in range(32):
        root += struct.pack(">I", len(free[n])) + b"".join(struct.pack(">I", a) for a in free[n])
    out = bytearray(4 + leaf_at + page)
    out[0:4] = struct.pack(">I", 1)
    out[4:36] = b"Bud1" + struct.pack(">III", root_at, 0x800, root_at) + bytes(16)
    for at, data in ((header_at, header), (root_at, root), (leaf_at, leaf)):
        out[4 + at:4 + at + len(data)] = data
    return bytes(out)


def layout(app_name, background):
    w, h = WINDOW
    window = {
        "WindowBounds": "{{200, 160}, {%d, %d}}" % (w, h + 28),  # and the title bar
        "ShowSidebar": False, "ShowStatusBar": False, "ShowTabView": False, "ShowToolbar": False,
        "ShowPathbar": False, "ContainerShowSidebar": False, "PreviewPaneVisibility": False, "SidebarWidth": 0,
    }
    icons = {
        "viewOptionsVersion": 1, "backgroundType": 2, "backgroundImageAlias": alias(background),
        "backgroundColorRed": 1.0, "backgroundColorGreen": 1.0, "backgroundColorBlue": 1.0,
        "gridOffsetX": 0.0, "gridOffsetY": 0.0, "gridSpacing": 100.0, "arrangeBy": "none",
        "showIconPreview": True, "showItemInfo": False, "labelOnBottom": True,
        "textSize": 13.0, "iconSize": float(ICON_SIZE), "scrollPositionX": 0.0, "scrollPositionY": 0.0,
    }
    plist = lambda d: plistlib.dumps(d, fmt=plistlib.FMT_BINARY)
    files = [
        (".", b"bwsp", "blob", plist(window)),
        (".", b"icvp", "blob", plist(icons)),
        (".", b"vSrn", "long", 1),
        ("Applications", b"Iloc", "blob", place(*APPLICATIONS_AT)),
        (app_name, b"Iloc", "blob", place(*APP_AT)),
    ]
    files.sort(key=lambda r: (r[0].lower(), r[1]))
    return ds_store([record(*r) for r in files])


def detach(mount):
    for _ in range(10):  # Spotlight may hold it for a moment
        if subprocess.run(["hdiutil", "detach", "-quiet", str(mount)]).returncode == 0:
            return
        time.sleep(2)
    run("hdiutil", "detach", "-force", mount)


def main():
    app, volume, out = Path(sys.argv[1]), sys.argv[2], Path(sys.argv[3])
    work = Path(tempfile.mkdtemp(prefix="todo-dmg-"))
    try:
        size = int(run("du", "-sk", app).split()[0]) // 1024
        image, mount = work / "rw.dmg", work / "volume"
        run("hdiutil", "create", "-quiet", "-size", f"{size + size // 10 + 40}m", "-fs", "HFS+", "-volname", volume, image)
        run("hdiutil", "attach", "-quiet", "-nobrowse", "-noautoopen", "-mountpoint", mount, image)
        try:
            run("ditto", app, mount / app.name)
            os.symlink("/Applications", mount / "Applications")
            (mount / ".background").mkdir()
            picture = mount / ".background" / "background.tiff"
            shutil.copy(ROOT / "apps/mac/Dmg/background.tiff", picture)
            icon = next((app / "Contents/Resources").glob("*.icns"), None)
            if icon:
                shutil.copy(icon, mount / ".VolumeIcon.icns")
                info = bytearray(32)
                info[8] = 0x04  # kHasCustomIcon
                run("xattr", "-wx", "com.apple.FinderInfo", info.hex(), mount)
            (mount / ".DS_Store").write_bytes(layout(app.name, picture))
            shutil.rmtree(mount / ".fseventsd", ignore_errors=True)
            run("sync")
        finally:
            detach(mount)
        out.unlink(missing_ok=True)
        run("hdiutil", "convert", "-quiet", image, "-format", "UDZO", "-imagekey", "zlib-level=9", "-o", out)
    finally:
        shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main()
