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
- **Glass window** that lets your desktop show through, on Windows 11 22H2 or later. Older versions get a plain background.
- **More than apps**: the main volume, the microphone, Windows sounds, the app in front, or everything that has no slider.
- **Tells you what is wrong** when the mixer is busy or not answering, with a button to fix it when there is one.
- Light and dark, English and Portuguese.

Already using deej? Open deej_v2 for the first time while deej is running and it copies your sliders. You can also do it later in the settings.

## Install

You need 64-bit Windows 10 or 11 and a mixer that already works with deej. The board does not need new firmware.

1. Download `deej_v2.exe` from the releases page.
2. Open it. If the original deej is running, deej_v2 offers to close it, because only one program can use the mixer at a time.

The app is not signed, so Windows may warn you the first time. Each release has a `.sha256` file to check the download.

Closing the window keeps deej_v2 working next to the clock. To quit, right-click its icon there.

## Hardware

deej_v2 reads what the deej firmware sends: one line per reading at 9600 baud, with a number from 0 to 1023 for each slider.

```
512|1023|0|77
```

To find the mixer, deej_v2 opens the USB serial ports one by one and keeps the first that sends lines like this. Opening a port can restart some boards. If that bothers another device, choose the mixer's port in the settings.

To build a mixer, follow [deej's instructions](https://github.com/omriharel/deej#build-your-own).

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

## Credits

- [Omri Harel](https://github.com/omriharel) and the [deej](https://github.com/omriharel/deej) contributors, for the original idea, the hardware, the protocol and the icon. If you like this, give deej a star.
- The libraries listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).

## License

[MIT](LICENSE). deej is also under the MIT license, copyright (c) 2020 Omri Harel.
