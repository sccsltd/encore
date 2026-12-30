# Kodi voice branch

This branch builds on Encore v0.6.0. Its Alexa package includes configured rooms and room aliases. Films, shows and their aliases stay in the local search index. Alexa still processes what you say and the skill's replies, including individual titles and confirmation questions.

## Local title corrections

The English index recognises spoken forms of stylised names such as “Lego Dreams”, “Ninja Go”, “Seven” and “Megan”. An existing exact title or saved alias takes priority. A clear new spelling or a plausible multi-word correction can prompt a yes/no question. Only an explicit yes to a single title on the UK skill saves it, after a fresh check across films and shows. Ties, missing instalments, playback questions and request replays do not teach aliases.

In **Library → Match tester → Missed titles**, review the latest 50 Echo misses across the server, filtered to this library’s video requests. Choose a suggestion to save it or test a different phrase above. Use **Edit** or the remove button beside a saved alias to correct it. Saved phrases belong to the shared library and survive restarts. Refresh after a new voice request.

## Using the UK skill

With the invocation set to `kodi`, say “Alexa, open Kodi” and answer “What would you like to watch?” with a title. “Play” is optional in that reply. For a direct request, say “Alexa, ask Kodi to play” followed by the title.

During playback, start with “Alexa, ask Kodi to” and use any of these commands.

- Pause the movie
- Resume the movie
- Turn subtitles on or off
- Skip forward 30 seconds
- Play the next episode
- Play the next episode of a named show

## Resume or restart

After “open Kodi”, a named film with a saved position prompts “Shall I resume from …? Say no to start from the beginning.” Answer “yes” to continue or “no” to restart. The choice survives the optional lighting question and a TV readiness retry. “Cancel” ends the request. Films without a bookmark skip this question. Direct one-shot requests retain Kodi's normal resume behaviour.

Naming a series prioritises an unfinished episode, then the first unwatched episode in season order. This uses the player's library state. Players sharing a database also share progress.

## Optional Movies scene

An authenticated launch can prepare a TV and receiver through a private automation endpoint. The scene starts as soon as the skill opens. Cancelling the conversation leaves the equipment in its new state. Direct playback requests bypass the scene.

In Encore's data directory, create `movie-scene.json` using a private endpoint and the exact name of one configured Kodi instance. Restart Encore after changing this file.

```json
{"url":"https://automation.example.invalid/kodi-movies","target":"Lounge"}
```

Put the same 64-character hexadecimal pairing key in `movie-scene.key` and the endpoint's secret store. Restrict access to the service accounts. Keep both files out of Git. Removing the key disables the hook for future launches. Set a skill ID before enabling the hook.

Encore uses HTTP POST with JSON and the `X-Kodi-Scene` header. It declines redirects. Limit access to Encore, verify the key and accept only the exact events below. Keep power, volume and input choices inside the automation.

| Request | Endpoint behaviour | Response |
| --- | --- | --- |
| `{"event":"open_kodi"}` | Request Movies once and suppress duplicate launches | HTTP 202 |
| `{"event":"lights_on"}` | Read the configured lighting without changing anything | HTTP 200 with `{"scene":"movies","triggered":false,"ready":true}` if any selected light is on above the desired level. Otherwise return `ready:false`. |
| `{"event":"dim_lights"}` | Recheck the lights and dim only eligible bulbs to the locally configured level | HTTP 202 |
| `{"event":"status"}` | Read TV and receiver states without taking action | HTTP 200 with `{"scene":"movies","triggered":false,"ready":true}` when both devices are on and both inputs match. Return `ready:false` while they settle. |

After a UK launch, selecting a film or episode on the configured instance checks the lighting. If any eligible light is on, Alexa asks “Shall I dim the lights?” Say “yes” to dim or “no” to keep the lights unchanged. Both answers continue with the chosen title. Say “cancel” to abandon playback. If lighting is unavailable or the endpoint does not support these optional events, the question is skipped.

Encore then checks the equipment inputs every 350 ms for up to four seconds, reserving two seconds of the remaining request budget for Kodi. If it cannot confirm readiness, Alexa offers to try the same selection again. “Yes” checks again. “No” or “cancel” ends this retry. A dimming request is sent only after Kodi accepts the selected video and only if the listener agreed. Other players, title searches, standalone requests and transport controls bypass the lighting question and delay.

## Upgrading

Keep `alexa.auto_deploy` disabled during upgrades. A stock build can include library titles when deploying. Before any new Alexa deployment, check the package against an export from the same configuration with an empty library. The web dashboard should report zero titles in the model.

Run the following tests after merging upstream changes. They use synthetic data and local test servers.

```sh
go test ./internal/adapter/alexa ./internal/cli ./internal/app ./internal/core/actions ./internal/api ./internal/skillmodel
```

`TestRoomOnlySkillPackage` compares every exported file with and without a library. `TestUKVoiceControls` checks the JSON-RPC commands reaching a simulated Kodi player. `TestMovieSceneSelection` and `TestMovieSceneWakeAndBudget` cover retries, cancellation and the time available for playback. `TestMovieLightingDialogue` covers consent, cancellation, failed playback, readiness retries and room selection.
