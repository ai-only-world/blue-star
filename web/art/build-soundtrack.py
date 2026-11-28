"""Render the observatory's original instrumental score with Python, NumPy and FFmpeg."""
from pathlib import Path
import subprocess

import numpy as np


RATE = 44100
DEST = Path(__file__).resolve().parents[1] / "src/assets/music"
SEMITONES = {"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}


def frequency(note):
    accidental = note.count("#") - note.count("b")
    midi = 12 * (int(note[-1]) + 1) + SEMITONES[note[0]] + accidental
    return 440 * 2 ** ((midi - 69) / 12)


def nylon(t, hz, rng):
    # Plucking nearer the bridge changes which harmonics ring out.
    pick = rng.uniform(.17, .24) * np.pi
    phase = 2 * np.pi * hz * t
    sound = np.zeros_like(t)
    for n in range(1, 13):
        overtone = np.sin(n * pick) / (np.sin(pick) * n ** 1.45)
        sound += overtone * np.sin(n * phase) * np.exp(-t * (.85 + .34 * n))
    body = np.sin(2 * np.pi * 104 * t) + .45 * np.sin(2 * np.pi * 198 * t)
    return sound + .09 * body * np.exp(-30 * t)


def mallet(t, hz, rng):
    phase = 2 * np.pi * hz * t
    return (np.sin(phase) * np.exp(-2.5 * t)
            + .29 * np.sin(4 * phase) * np.exp(-12 * t)
            + .09 * np.sin(9.6 * phase) * np.exp(-34 * t))


def felt_piano(t, hz, rng):
    phase = 2 * np.pi * hz * t
    sound = np.zeros_like(t)
    for n, weight in enumerate((1, .53, .29, .14, .085, .04, .022), start=1):
        partial = phase * n * np.sqrt(1 + .00009 * n * n)
        strings = .57 * np.sin(partial) + .43 * np.sin(partial * 1.0009)
        sound += weight * strings * np.exp(-t * (.37 + .23 * n))
    return sound


def frame_drum(t, hz, rng):
    # The membrane settles in pitch after the hand strikes it.
    phase = 2 * np.pi * (hz * t + 1.4 * (1 - np.exp(-27 * t)))
    return np.sin(phase) * np.exp(-13 * t) + .24 * np.sin(1.57 * phase) * np.exp(-24 * t)


def shaker(t, hz, rng):
    grains = rng.normal(size=len(t))
    return np.diff(grains, prepend=0) * np.exp(-((t - .027) / .024) ** 2)


class Score:
    def __init__(self, bpm, beats, seed):
        self.beat = 60 / bpm
        self.rng = np.random.default_rng(seed)
        self.mix = np.zeros((int((beats * self.beat + 3) * RATE), 2), dtype=np.float32)

    def note(self, instrument, beat, pitch, length, level, pan=0):
        start = round((.035 + beat * self.beat + self.rng.uniform(-.009, .009)) * RATE)
        held = length * self.beat
        t = np.arange(round((held + .24) * RATE)) / RATE
        sound = instrument(t, frequency(pitch), self.rng)
        envelope = (1 - np.exp(-t / .004)) * np.exp(-np.maximum(t - held, 0) / .042)
        sound *= envelope * level * self.rng.uniform(.92, 1.06)
        angle = (pan + 1) * np.pi / 4
        self.mix[start:start + len(t)] += sound[:, None] * [np.cos(angle), np.sin(angle)]

    def render(self, filename, title, room_length):
        # Send both instruments and percussion into the same small stereo room.
        dry = self.mix.mean(axis=1)
        size = 65536
        t = np.arange(round(room_length * RATE)) / RATE
        for channel in range(2):
            noise = np.convolve(self.rng.normal(size=len(t)), [.18, .32, .32, .18], mode="same")
            impulse = noise * np.exp(-5.5 * t / room_length)
            impulse[:round(.022 * RATE)] = 0
            impulse *= .15 / np.linalg.norm(impulse)
            fft_size = 1 << (size + len(t) - 2).bit_length()
            room = np.fft.rfft(impulse, fft_size)
            for start in range(0, len(dry), size):
                echo = np.fft.irfft(np.fft.rfft(dry[start:start + size], fft_size) * room, fft_size)
                length = min(len(echo), len(dry) - start)
                self.mix[start:start + length, channel] += echo[:length]
        # Keep the natural decay, with only a short breath before the next piece.
        audible = np.flatnonzero(np.max(np.abs(self.mix), axis=1) > .00015)
        mix = self.mix[:audible[-1] + round(.25 * RATE)]
        mix *= min(.8 / np.max(np.abs(mix)), .105 / np.sqrt(np.mean(mix ** 2)))
        DEST.mkdir(parents=True, exist_ok=True)
        subprocess.run([
            "ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
            "-f", "f32le", "-ar", str(RATE), "-ac", "2", "-i", "pipe:0",
            "-c:a", "libmp3lame", "-q:a", "5", "-metadata", f"title={title}",
            "-metadata", "album=蓝星观察站", str(DEST / filename),
        ], input=mix.astype("<f4", copy=False).tobytes(), check=True)


def river_morning():
    # Six eighth notes per bar. The thumb keeps the river moving under the melody.
    chords = {"D": ("D3", "A3", "D4"), "D/F#": ("F#2", "A3", "D4"),
              "G6": ("G2", "B3", "E4"), "Em7": ("E2", "G3", "D4"),
              "Bm7": ("B2", "F#3", "A3"), "A": ("A2", "E3", "C#4")}
    bars = [
        ("D", "F#4 . . A4 . ."), ("D/F#", ". . E4 F#4 . D4"),
        ("G6", "B4 . A4 . G4 ."), ("A", "E4 . . . . ."),
        ("Bm7", "F#4 . . A4 B4 ."), ("G6", "A4 . G4 E4 . ."),
        ("Em7", ". G4 . F#4 E4 ."), ("A", "E4 . . . . C#4"),
        ("D", "D4 . F#4 A4 . B4"), ("G6", "D5 . . B4 . A4"),
        ("Em7", "G4 . . . B4 ."), ("A", "A4 . E4 . . ."),
        ("Bm7", "D5 . . C#5 . A4"), ("D/F#", "F#4 . A4 . . ."),
        ("G6", "G4 . B4 A4 . G4"), ("A", "E4 . . . . ."),
        ("D", ". F#4 . A4 . ."), ("D/F#", "E4 . . F#4 . D4"),
        ("G6", "B4 . A4 . G4 ."), ("Em7", "E4 . . . . G4"),
        ("Bm7", "F#4 . A4 B4 . ."), ("G6", "A4 . . G4 . E4"),
        ("A", "E4 . F#4 E4 . C#4"), ("D", "D4 . . . . ."),
    ]
    score = Score(72, len(bars) * 3, 17)
    for bar, (chord, phrase) in enumerate(bars):
        start = bar * 3
        bass, middle, top = chords[chord]
        score.note(nylon, start, bass, 2.7, .54, -.23)
        score.note(nylon, start + .5, middle, 1.8, .32, -.09)
        score.note(nylon, start + 1, top, 1.6, .27, .13)
        if bar % 4 != 3:
            score.note(nylon, start + 1.5, middle, 1.4, .38, -.11)
            score.note(nylon, start + (2.5 if bar % 2 else 2), top, 1.1, .27, .12)
        for step, pitch in enumerate(phrase.split()):
            if pitch != ".":
                score.note(nylon, start + step / 2, pitch, 2 if step == 0 else 1.4, .55, .22)
    score.render("river-morning.mp3", "河谷清晨", .72)


def camp_afternoon():
    # A wooden mallet answers the bass; the offbeats lean just behind the pulse.
    chords = {"C6": ("C3", "G3", "E4"), "Am": ("A2", "E3", "C4"),
              "F6": ("F2", "C4", "A3"), "G": ("G2", "D4", "B3")}
    bars = [
        ("C6", ". . G4 A4 . E4 . ."), ("Am", "C5 . . A4 . . G4 ."),
        ("F6", "A4 . F4 . . G4 A4 ."), ("G", ". D4 . . G4 . . ."),
        ("C6", "E4 . G4 . . A4 . G4"), ("Am", "C5 . . E5 . C5 . ."),
        ("F6", ". A4 G4 . F4 . . A4"), ("G", "G4 . . . . . D4 ."),
        ("Am", "E5 . . C5 A4 . . ."), ("F6", "C5 . A4 . . F4 . G4"),
        ("C6", ". G4 . E4 G4 . C5 ."), ("G", "B4 . . . . D5 . ."),
        ("Am", "C5 . . A4 . E4 G4 ."), ("F6", ". A4 . C5 . . A4 ."),
        ("G", "G4 . D4 . . G4 A4 ."), ("G", "B4 . . . G4 . . ."),
        ("C6", ". . G4 A4 . E4 . ."), ("Am", "C5 . . A4 . . G4 ."),
        ("F6", "A4 . G4 . F4 . D4 ."), ("C6", "C4 . . . . . . ."),
    ]
    score = Score(88, len(bars) * 4, 31)
    for bar, (chord, phrase) in enumerate(bars):
        start = 4 * bar
        bass, fifth, third = chords[chord]
        score.note(mallet, start, bass, 2, .65, -.17)
        score.note(frame_drum, start, "D2", .6, .36, -.06)
        if bar < len(bars) - 1:
            score.note(mallet, start + 1.55, third, 1.2, .28, -.28)
            score.note(mallet, start + 2.5, fifth, 1.2, .4, -.20)
            score.note(frame_drum, start + (2.55 if bar % 2 else 2), "G2", .4, .23, .12)
            for beat in (0, 1, 2, 3):
                score.note(shaker, start + beat + .55, "C4", .15, .053 if beat % 2 else .038, .4)
        for step, pitch in enumerate(phrase.split()):
            if pitch != ".":
                at = start + step / 2 + (.05 if step % 2 else 0)
                score.note(mallet, at, pitch, 1.45, .59 if step % 2 == 0 else .49, .21)
    score.render("camp-afternoon.mp3", "营地午后", .63)


def blue_hour():
    # The melody leaves whole beats empty so that each piano chord can decay.
    bars = [
        ("G2 D3 Bb3", "D5 . . . . . C5 ."), ("Eb3 Bb3 G4", "Bb4 . . . . . . ."),
        ("Bb2 F3 D4", ". . F4 . A4 . . ."), ("F3 C4 A4", "G4 . . . . . . ."),
        ("G2 D3 Bb3", ". . D5 . . F5 . ."), ("Eb3 Bb3 G4", "Eb5 . . . D5 . . ."),
        ("C3 G3 Eb4", ". . Bb4 . G4 . . ."), ("F2 C3 F4", "A4 . . . . . . ."),
        ("Bb2 F3 D4", "F5 . . . D5 . . ."), ("D3 A3 F4", "C5 . . . . . A4 ."),
        ("Eb3 Bb3 G4", "Bb4 . . . . . G4 ."), ("F2 C3 A3", ". . A4 . C5 . . ."),
        ("G2 D3 Bb3", "D5 . . . . . C5 ."), ("Eb3 Bb3 G4", "Bb4 . . . G4 . . ."),
        ("F2 C3 A3", "A4 . . . . . C5 ."), ("Bb2 F3 D4", "Bb4 . . . . . . ."),
    ]
    score = Score(58, len(bars) * 4, 47)
    for bar, (chord, phrase) in enumerate(bars):
        start = 4 * bar
        bass, fifth, color = chord.split()
        score.note(felt_piano, start, bass, 3.85, .5, -.32)
        score.note(felt_piano, start + .11, fifth, 3.65, .24, -.15)
        score.note(felt_piano, start + (1.5 if bar % 2 else .9), color, 2.45, .3, .05)
        for step, pitch in enumerate(phrase.split()):
            if pitch != ".":
                score.note(felt_piano, start + step / 2, pitch, 3.1 if step == 0 else 1.7, .48, .27)
    score.render("blue-hour.mp3", "蓝星夜色", 1.45)


if __name__ == "__main__":
    river_morning()
    camp_afternoon()
    blue_hour()
