# deej_v2

A Windows app for physical volume sliders. Plug in a deej mixer, drag your apps onto its sliders, and see them move on screen.

> **Inspired by [deej](https://github.com/omriharel/deej), created by [Omri Harel](https://github.com/omriharel).** The mixer, its firmware and the way it talks to the computer are his work and that of the deej community. deej_v2 is an unofficial project with its own code. It is not affiliated with deej or endorsed by its author.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/light.png">
  <img alt="deej_v2 with four sliders and the list of apps" src="docs/dark.png">
</picture>

## What it does

- **Finds the mixer by itself**, and connects again when the cable or the connection fails.
- **Drag and drop**: put any app on a slider. The change applies straight away, with no file to edit.
- **Search**: type a name to find any installed program, open or not, including Microsoft Store apps.
- **Live sliders** that follow the real ones, in the colour of each app's icon. They light up with the sound the app is making.
- **Colourful glass** that lets a little of your desktop show through, on Windows 11 22H2 or later.
- **More than apps**: the main volume, the microphone, Windows sounds, the app in front, or everything that has no slider.
- **Tells you what is wrong** when the mixer is busy or not answering, with a button to fix it when there is one.
- Light and dark, English and Portuguese.

Already using deej? Open deej_v2 for the first time while deej is running and it copies your sliders. You can also do it later in the settings.

## Install

You need 64-bit Windows 10 or 11 and a slider box. One that works with deej works here as it is; for a new one, see [Connect your board](#connect-your-board).

1. Download `deej_v2.exe` from the releases page.
2. Open it. If the original deej is running, deej_v2 offers to close it, because only one program can use the mixer at a time.

The app is not signed, so Windows may warn you the first time. Each release has a `.sha256` file to check the download.

Closing the window keeps deej_v2 working next to the clock, with almost no use of the processor. To quit, right-click its icon there.

## Connect your board

The sliders are wired to a small board, such as an Arduino, an ESP32 or a Raspberry Pi Pico. The board reads them and sends their positions to the computer over its USB cable.

```
sliders  →  analog pins of the board  →  USB cable  →  COM port in Windows  →  deej_v2
```

**You do not need to know the COM port.** Windows gives each board a number, such as COM3, and it can be different on another computer or in another USB socket. deej_v2 finds the board each time:

1. It tries the port that worked last time.
2. If the mixer is not there, it opens the other USB serial ports one by one, and keeps the first that sends slider positions. A port that sends anything else is left alone until it is unplugged.
3. If the connection is lost, it starts again by itself.

Opening a port can restart some boards. If the search bothers another device, such as a 3D printer, choose the mixer's port in the settings.

### The program on the board

- **Already works with deej?** You do not need to change anything.
- **Arduino Uno, Nano or similar:** follow [deej's instructions](https://github.com/omriharel/deej#build-your-own) and use its program.
- **ESP32 or Raspberry Pi Pico:** open [`firmware/sliders/sliders.ino`](firmware/sliders/sliders.ino) in the Arduino IDE, write your pins at the top, choose your board and upload it.

Any other board works if it sends lines like this at 9600 baud: one number from 0 to 1023 for each slider, up to 16 sliders, several times a second.

```
512|1023|0|77
```

### Wiring

Each slider is a potentiometer with three contacts. The two ends go to power and `GND`, and the middle one (the wiper) goes to an analog pin.

| Board | Power | Analog pins to use |
|---|---|---|
| Arduino Uno, Nano | `5V` | `A0` to `A5` |
| ESP32 | `3V3` | GPIO 32 to 39 |
| ESP32-S3 | `3V3` | GPIO 1 to 10 |
| ESP32-C3 | `3V3` | GPIO 0 to 4 |
| Raspberry Pi Pico | `3V3` | GP26 to GP28 |

Never connect the sliders of an ESP32 or a Pico to 5 V: it can damage the board. Not every board brings out all of these pins, so check the drawing of yours.

### If it is not found

- **Look for the board** in Windows' Device Manager, under *Ports (COM & LPT)*. Unplug it and plug it in to see which one it is.
- **It is not there:** try another USB cable, because some only charge. Some boards also need the driver of their USB chip, usually CP210x or CH340.
- **It is there, but deej_v2 does not connect:** close the Arduino IDE's Serial Monitor and anything else that uses the port.
- **You just uploaded the program:** unplug the board and plug it back in, so that deej_v2 tries it again.
- **ESP32 with your own program:** it reads from 0 to 4095 unless you call `analogReadResolution(10)`, and deej_v2 ignores those lines.
- **ESP32-S3 or C3 plugged into its own USB:** turn on *USB CDC On Boot* in the Arduino IDE and upload again.

deej_v2 has been used with a Raspberry Pi board so far. The ESP32 steps have not been tried on a real one yet; please open an issue if something does not match.

## Differences from deej

- deej_v2 does not control devices by name, such as `Speakers (Realtek Audio)`.
- It only runs on Windows.
- An app or control can only be on one slider.

## Privacy and security

- deej_v2 has no accounts and no telemetry, and its own code never connects to the internet.
- It runs without administrator rights. Only the **Restart mixer** button asks Windows for permission, to run `pnputil` on the mixer's USB device.
- Your settings stay in `%APPDATA%\deej_v2\config.json`.

## Build it yourself

You need [Go](https://go.dev/dl/), [Node.js](https://nodejs.org/) and the Wails command:

```
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
wails3 task build
```

The result is `bin/deej_v2.exe`. Other tasks:

| Command | What it does |
|---|---|
| `wails3 task demo` | Serves the interface at http://localhost:8080 with a pretend mixer |
| `wails3 task test` | Runs every check |

`deej_v2.exe --demo` shows the same demo in the app's own window. The demo never changes a volume.

| Folder | Contents |
|---|---|
| `internal/mixer` | Serial protocol, finding the mixer and reconnecting |
| `internal/audio` | Windows volumes |
| `internal/engine` | What happens when a slider moves |
| `internal/config` | Settings and the import from deej |
| `internal/system` | App names and icons, and restarting the mixer |
| `frontend` | Interface, in React and Tailwind |
| `firmware` | Program for an ESP32 or Raspberry Pi Pico |

## Suggestions

Have an idea, or found a problem? [Open an issue](https://github.com/thebadass04/deej_v2/issues/new/choose). To send code, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Buy me a coffee

deej_v2 is free, and I make it in my free time. If it makes your day easier, you can [buy me a coffee](https://www.buymeacoffee.com/thebadass04). Thank you!

<a href="https://www.buymeacoffee.com/thebadass04"><img alt="QR code for buymeacoffee.com/thebadass04" src="docs/buy-me-a-coffee.png" width="220"></a>

This goes to the author of deej_v2, not to the author of the original deej.

## Credits

- [Omri Harel](https://github.com/omriharel) and the [deej](https://github.com/omriharel/deej) contributors, for the original idea, the hardware, the protocol and the icon. If you like this, give deej a star.
- The libraries listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).

## License

[MIT](LICENSE). deej is also under the MIT license, copyright (c) 2020 Omri Harel.
