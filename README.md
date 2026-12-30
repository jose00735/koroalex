# Koroalex

Lets Alexa open, close and control things on a Plasma 6 desktop, with orders in Spanish. Made for Arch Linux; it works with [KoroKodi](https://github.com/jose00735/korokodi) for films and series.

There are two ways in, and both understand the same orders:

| | What you say | What it needs |
|---|---|---|
| **At home** (on from the start) | "Alexa, enciende Kodi", "Alexa, pon Bafle al 35 por ciento", "Alexa, apaga la película" | An Echo on the same network. No accounts, no internet |
| **Private skill** (off until you set it up) | "Alexa, dile a mi compu que suba el volumen del parlante bluetooth a 35", "…que reproduzca Matrix" | Your Amazon developer account and a public HTTPS address: [docs/skill.md](docs/skill.md) |

At home, Koroalex looks like a Philips Hue bridge, and each thing in your list is one of its lamps. Alexa decides what can be said to a lamp: on, off and a percentage. For "Alexa, abre Kodi" word for word, create a routine in the Alexa app: *when I say* "abre Kodi" → *smart home* → Kodi → on.

## Install

    ./make-arch-package.sh --install
    systemctl --user enable --now koroalex

Then say "Alexa, descubre dispositivos".

## The window

"Koroalex" in the menu (or `koroalex ventana`) has two tabs: the history of every order with what came of it, and the connection. That one says whether Alexa and this PC are in sync, from what the Echo really did, and guides you through the missing step. The history stays on this PC, in `~/.local/state/koroalex`. The interface is a web page in `window/ui`, drawn by [Servo](https://servo.org) in a window of its own; it cannot reach the network.

## Allowing and blocking

The Koroalex icon in Plasma's system tray is a switch: one click blocks every order from Alexa, another one allows them again. It stays as you left it after a restart. Middle click opens the window. It can also be added to a panel by itself ("Koroalex" among the widgets), and `koroalex bloquea` / `koroalex permite` do the same. Orders you give on this PC always work.

## Natural phrases

The window's *Conexión* tab lists a phrase for each thing ("pausa la película", "siguiente capítulo", "bloquea el computador") and how to make a routine of it in the Alexa app. They come from `say_on` and `say_off` in the configuration. Do not name a speaker "Parlante": Alexa takes it for its own volume.

## Ordinary Spanish

Nothing has to be said word for word. "Oye, ¿me pones la peli de Shrek?", "quiero ver Shrek" and "póngame Shrek" are the same order; so are "más duro", "no se oye" and "súbele". `natural.go` does it with rules, on this PC; `natural_test.go` has the phrases that must keep working. This is for the skill, the window and `koroalex di`: a routine only starts with the phrases you typed in the Alexa app.

## Netflix off

Film orders from Alexa need KoroKodi to be open. Through the skill Alexa asks: "Netflix está apagado. ¿Lo enciendo?", and after "sí" it opens and does what was asked. The devices at home cannot ask, because Alexa allows no conversation with a lamp: they answer that they are not available, and the history says why.

## With the skill

Once the skill has its id, the devices that only stand for a film order (stop, next episode, skip, subtitles, surprise) are no longer offered: the skill does that, and a lamp called "Final" only catches sentences meant for something else. `keep: true` in a device keeps it. The skill asks before it turns the PC off, restarts or suspends it, and keeps listening when it did not find something.

## Orders

Try any of them without Alexa: `koroalex di "abre kodi"`

- "abre Firefox", "cierra Kodi", "cierra esta ventana", "muestra el escritorio", "abre YouTube"
- "sube el volumen del parlante bluetooth a 35", "baja el volumen", "silencia el parlante", "quita el silencio"
- "reproduce Matrix", "pon Breaking Bad", "adelanta 5 minutos", "quita los subtítulos": everything KoroKodi understands. If it is closed, a film opens it
- "pausa", "sigue", "siguiente": the film, or any other player if there is no film
- "bloquea la pantalla", "apaga la pantalla"; "apaga el computador", "reinicia el computador" and "suspende el computador" only with `power: true`. The first two wait 30 seconds, with a notice to cancel; "cancela" and blocking the orders stop them too. They are not done if Alexa switches several things at once, as with "apaga todo"

Your names for programs and speakers, and the list Alexa finds, are in `~/.config/koroalex/config.yaml`.

## Who can give orders

The way at home has no passwords, because Echos do not send any: anyone on your network can use the things in your list, and nothing else. `echo: allow:` limits it to the addresses of your Echos. The skill only accepts requests signed by Amazon, less than 150 seconds old, for your skill.

## Tests

    go test ./...

`tests/window.sh` uses the window and takes pictures of the window in its different states. `tests/widget.sh` puts the widget in a Plasma of its own. `tests/live.py` runs inside KoroKodi's isolated session (`tests/live.sh` in that repository).
