#!/usr/bin/env python3
"""Plays a move in the built app on the running emulator, by touch.

It leaves screenshots in dist, and fails unless the orb shows up on the board.
"""
import subprocess
import time

APP = "io.github.gearboxgit.chainreaction"


def adb(*args):
    return subprocess.run(["adb", *args], check=True, stdout=subprocess.PIPE).stdout


class Screen:
    """A screenshot, addressed in the game's design units (see internal/gfx)."""

    def __init__(self, name):
        raw = adb("exec-out", "screencap")
        self.w, self.h = (int.from_bytes(raw[i:i + 4], "little") for i in (0, 4))
        self.pixels = raw[len(raw) - self.w * self.h * 4:]
        with open(f"dist/smoke-{name}.png", "wb") as f:
            f.write(adb("exec-out", "screencap", "-p"))

    def place(self, x, y):
        scale = min(self.w / 1280, self.h / 800)
        return int(x * scale + (self.w - 1280 * scale) / 2), int(y * scale + (self.h - 800 * scale) / 2)

    def orange(self, x, y, side):
        """Counts orange pixels in a square around a point."""
        left, top = self.place(x - side / 2, y - side / 2)
        right, bottom = self.place(x + side / 2, y + side / 2)
        n = 0
        for py in range(max(top, 0), min(bottom, self.h)):
            for px in range(max(left, 0), min(right, self.w)):
                r, g, b = self.pixels[(py * self.w + px) * 4:][:3]
                n += r > 150 and r > 1.4 * g and g > 1.4 * b
        return n

    def tap(self, x, y):
        adb("shell", "input", "tap", *map(str, self.place(x, y)))
        time.sleep(3)


adb("shell", "settings", "put", "secure", "immersive_mode_confirmations", "confirmed")
adb("shell", "settings", "put", "global", "hide_error_dialogs", "1")
adb("install", "-r", "dist/ChainReaction.apk")
adb("shell", "am", "start", "-W", "-n", f"{APP}/.MainActivity")
time.sleep(15)

title = Screen("title")
title.tap(200, 454)  # Two players, one screen
title.tap(170, 516)  # Start game
cell = 441.4, 358.6  # E4
before = Screen("empty").orange(*cell, 60)
title.tap(*cell)
after = Screen("played").orange(*cell, 60)
print(f"::notice::{before} orange pixels on E4 before the move and {after} after it")
adb("shell", "pidof", APP)
if before > 20 or after < 200:
    raise SystemExit("the move did not show up on the board")
