# The private skill

The window has all of this step by step, with drawings, under **Hablar natural**: `koroalex ventana`. This is the short version.

With it Alexa passes on free phrases: "Alexa, dile a **mi netflix** que reproduzca Matrix". It stays in development mode: only Echos of your own Amazon account can use it, and it does not have to be published.

**This puts an address on the internet that reaches your PC.** Only `/alexa` is served there, and requests that Amazon did not sign for your skill are refused.

1. **An HTTPS address.** With Tailscale: `sudo pacman -S tailscale`, `sudo systemctl enable --now tailscaled`, `sudo tailscale up --hostname=pc` (the name ends up in public certificate logs), and then `sudo tailscale funnel --bg 47890`. It shows an address such as `https://pc.something.ts.net`.
2. **The skill.** At <https://developer.amazon.com/alexa/console/ask>, with the same Amazon account as your Echo: *Create skill*, language Spanish, for the same country as your Echo's language, type *Custom*, hosting *Provision your own*.
3. **What it understands.** `koroalex modelo > modelo.json`, paste it under *Interaction Model → JSON Editor*, save and build.
4. **Where it goes.** *Endpoint → HTTPS*: your address followed by `/alexa`. For the certificate choose the option for a certificate from a trusted authority.
5. **Turn it on.** Copy the skill's id (`amzn1.ask.skill…`) and run `koroalex skill ID` and then `systemctl --user restart koroalex`.
6. In the console's *Test* tab choose *Development*, and try: "dile a mi netflix que abra Kodi".

To close it again: `sudo tailscale funnel reset`, and empty the `id`.

`skill: name:` changes "mi netflix"; build the model again afterwards. Amazon's own words win: "Alexa, para" never reaches the skill, but "dile a mi netflix que pare la película" does.
