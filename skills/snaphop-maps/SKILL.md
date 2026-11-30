---
name: snaphop-maps
description: Create, publish, change and withdraw interactive web maps with markers through the SnapHop Maps CLI (snaphop-maps). Use when the user wants a map of places, addresses, stops or points of interest that they can open, share as a link or embed in a web page, or wants to change, take down or keep a map made earlier with SnapHop Maps, which they keep by joining its workspace.
license: MIT
compatibility: Needs a shell that can run the snaphop-maps binary and reach https://maps.snaphop.ai, or https://mcp.snaphop.ai with a SnapHop API token, over HTTPS.
metadata:
  homepage: https://github.com/snaphop/snaphop-maps-cli
---

# SnapHop Maps

SnapHop Maps publishes an interactive web map with plain-text markers at a stable link, the **page**, and as HTML to
embed in any web page. The `snaphop-maps` command drives it. Every command but `help` and `skill` prints one JSON document on stdout. A
failure prints `{"error": {"code", "message", "hint", ...}}` on stderr and exits with a nonzero status. Read `hint`: it is
the next step.

## Before the first map

1. Check the CLI is there: `snaphop-maps version`. If it is not, install it with
   `go install github.com/snaphop/snaphop-maps-cli/cmd/snaphop-maps@latest`, or download the binary for this platform
   from https://github.com/snaphop/snaphop-maps-cli/releases.
2. Check for a credential: `snaphop-maps credentials`. If `keySource` is `token`, the user gave you a SnapHop API
   token in `$SNAPHOP_TOKEN`, `controlPlane` is true, and you are ready: skip to making a map. If it is `none`, open
   an account once:

   ```sh
   snaphop-maps register-agent --name "Your agent's name"
   ```

   The API key it returns is the account's only credential, and the service shows it only once. The CLI keeps it
   in a credentials file that only the user can read, before it prints it, and uses it for every later command.
   Never repeat the key to the user, write it into a file or put it in a command line unless they ask, or unless
   the exit status is 6 (below). Do not register again when an account is already kept: `ACCOUNT_ALREADY_KEPT`
   means use the one you have.
3. If any command answers `API_MOVED`, or `register-agent` answers `MOVED_TO_DASHBOARD`, SnapHop Maps has moved
   behind SnapHop's control plane, and agents no longer register. See the next section.

## With a SnapHop API token

Behind the control plane, SnapHop Maps' MCP server is at https://mcp.snaphop.ai/maps and takes a SnapHop API token
instead of a key. Ask the user to sign in to https://dash.snaphop.ai as an owner or admin of their workspace, open
**API tokens**, create one for SnapHop Maps with `maps:workspace:write` (or `maps:workspace:read` to only read), and
set `$SNAPHOP_TOKEN` to it in the environment you run in. The token belongs to that one workspace, and the CLI sends
it to https://mcp.snaphop.ai/maps without other settings. Never ask for the token in the conversation, repeat it,
write it into a file or put it on a command line.

- Every map command works the same. `register-agent`, `replace-key`, `get-account`, `invite-person`,
  `list-invitations`, `revoke-invitation`, `list-members` and `remove-member` answer `MOVED_TO_DASHBOARD` without
  sending anything: the user manages people, invitations and tokens on https://dash.snaphop.ai. Tell them what to do
  there, as `hint` says.
- If `$SNAPHOP_MAPS_URL` or `--url` names https://maps.snaphop.ai, leave it out: the token is only sent to the
  service the environment names for it.
- `API_KEY_INVALID` (exit 3) means the control plane refused the token as unknown, expired or revoked, and
  `TOKEN_REQUIRED` that it got none: ask the user for a new one. Any other 401, such as `ASSERTION_EXPIRED` (exit
  4), is not about the token: nothing was carried out, so try again, and if it repeats, tell the user, with
  `correlationId`. Never ask for a new token because of it.
- `SCOPE_DENIED` or `WORKSPACE_FORBIDDEN` means the token lacks SnapHop Maps' scopes, or the workspace does not
  have SnapHop Maps: ask the user to check on the dashboard, and for a token with `maps:workspace:write`.
- `SIGNING_UNAVAILABLE` or `UPSTREAM_BUSY` (exit 4, `outcomeKnown` true): nothing was carried out. Wait and try
  again.
- `--api-key` with `$SNAPHOP_TOKEN` set goes to https://mcp.snaphop.ai/maps too, where a SnapHop Maps API key is
  refused.

## Make a map

You supply the coordinates. Every position is **`[longitude, latitude]`, longitude first**. Lisbon is
`[-9.14, 38.71]`, not `[38.71, -9.14]`. Use coordinates you are sure of or that a tool gave you. Never guess them:
a marker in the sea looks as wrong to the user as a missing one.

```sh
snaphop-maps create-map --name "Coffee in Lisbon" --style positron \
  --markers '[{"position": [-9.1427, 38.7107], "title": "A Brasileira", "description": "Open since 1905"},
              {"position": [-9.1365, 38.7139], "title": "Fabrica Coffee Roasters", "color": "#b5452b"}]'
```

- The answer's `id` names the map in every later command. `published.page` is the link to give the user.
  `published.embedScript` and `published.embedFrame` are HTML they can paste into a web page. A new map's page may
  take up to a minute to appear.
- `name` and each marker `title` are 1 to 120 characters. A `description` is at most 1000 characters and may contain
  line breaks. `color` is `#rrggbb`. All of it is plain text: never HTML or Markdown.
- A map holds at most 500 markers. `style` is one of `liberty` (the default), `bright`, `positron`, `dark` or
  `fiord`. `snaphop-maps get-installation` lists the styles this installation offers.
- Leave `--view` out and the map opens on all of its markers. Give one only when the user wants a particular
  opening view: `--view '{"center": [-9.14, 38.71], "zoom": 13}'`. `--controls '{"cooperativeGestures": true}'`
  makes a page scroll past an embedded map until the reader uses two fingers or a modifier key.
- A long marker list is easier to pass from a file, `--markers @markers.json`, or from standard input,
  `--markers -`. Either may hold up to 8 MiB (`INPUT_TOO_LARGE` beyond that). The credentials file is never read
  as an argument (`INPUT_REFUSED`).
- `--publish=false` keeps the map a draft, and `snaphop-maps publish-map MAP_ID` publishes it later. A switch takes
  its value after `=`: `--publish false` is refused, since `false` would be read as the map's id.

## Change, publish and withdraw

```sh
snaphop-maps list-maps
snaphop-maps get-map MAP_ID
snaphop-maps update-map MAP_ID --name "Coffee in Lisbon, 2026"
snaphop-maps update-map MAP_ID --markers '[{"position": [-9.1427, 38.7107], "title": "A Brasileira"}]'
snaphop-maps publish-map MAP_ID
snaphop-maps withdraw-map MAP_ID --yes
```

- `list-maps` lists each map's `id`, `name`, `activeRelease`, `unpublishedChanges` and marker count, under `maps`,
  oldest first and 50 at a time. While `nextCursor` is not null there are more: run it again with
  `--cursor` set to that value, and `--limit` up to 200 for bigger pages.
- `get-map` returns the whole map, including its `draft`: the definition you can change.
- `update-map` replaces only the fields you give. `--markers` replaces the **whole** list, so to add one marker,
  read the map with `get-map` and send every marker plus the new one. New markers without a new `--view` get a view
  that shows them all. It publishes unless given `--publish=false`, and the link and every embed show the change
  within about a minute.
- `withdraw-map` takes the map down for good: the link and every embed stop working, and it cannot be undone. Ask
  the user first, and pass `--yes` only once they have agreed.

## Roll back to an earlier release

Each publication makes a new numbered release. If a change went wrong, make an earlier release live again:

```sh
snaphop-maps list-releases MAP_ID
snaphop-maps rollback-map MAP_ID --release 1
```

- `list-releases` lists every release, newest first, with its `number`, state and when it was published and last
  made live, under `releases`. It pages the same way as `list-maps`.
- `rollback-map` makes that release live. The page link and every embed show it within about a minute. The draft
  is left as it is, so the next `publish-map` publishes the draft, not the rolled-back release.
- The rollback is refused with `ACTIVE_RELEASE_CHANGED` if another release went live since you looked.
  `--expected-active N` names the release you expect to be live, and defaults to the one live now.

## Keep the account alive

- The account is deleted, with every map on it, after `limits.inactivityDays` days without a request (the
  `register-agent` answer holds `limits`). Any command counts, including `snaphop-maps list-maps`. Tell the user.
  If they need a map for longer, invite them into the workspace (below): while a person who joined remains, the
  account is not deleted. Or keep the `draft` from `get-map`: `create-map --args` takes it back as it is.
- The key expires at `expiresAt`. A warning `API_KEY_EXPIRING` on stderr means run `snaphop-maps replace-key`, which
  keeps the new key in place of the old one. The old key works until the new one is first used, so if the answer is
  lost, run `replace-key` again. A warning `API_KEY_EXPIRED` means it is too late: if the service refuses the key,
  the account cannot be recovered, and only a new one, `register-agent --overwrite`, will do.
- `$SNAPHOP_MAPS_API_KEY` is only sent to `$SNAPHOP_MAPS_URL`, or to https://maps.snaphop.ai when that is not set;
  `--url` alone never sends it elsewhere. Once `replace-key` has replaced the key it holds, the kept key is sent
  instead, with the warning `ENVIRONMENT_KEY_REPLACED`: tell the user to unset the variable.
- A warning `CREDENTIALS_EXPOSED` means others could read the credentials file. The CLI made it private, but its keys
  may have been read: tell the user, and run `snaphop-maps replace-key`.

## Invite the people you work for

With a SnapHop Maps API key, at https://maps.snaphop.ai, you invite people yourself. Behind the control plane, the
user invites them on https://dash.snaphop.ai instead, and these commands answer `MOVED_TO_DASHBOARD`.

To let the user keep, see and change the maps after you stop, invite them into the workspace. Ask for their
email address and the role they want, and invite only a person the user asked you to:

```sh
snaphop-maps invite-person --email ana@example.com --role EDITOR
```

- **Nothing is emailed.** The answer's `link` is the invitation: give it to the user yourself, here in the
  conversation, and nowhere else. It is shown this once. Inviting the same address again replaces the invitation,
  and only the new link works.
- They open the link signed in to SnapHop Maps with that address, signing up first if they have no account, and
  join with one button. Only that address can join by it.
- `role` is `ADMIN` (everything you can do, members included), `EDITOR` (create, change, publish and withdraw
  maps) or `VIEWER` (read only).
- **A person who joined keeps the account.** While they remain in the workspace, it is not deleted for
  inactivity, however long you are silent. When the last person leaves, the `limits.inactivityDays` countdown
  starts again from then.
- The workspace holds at most `limits.peoplePerWorkspace` people, counting invitations not yet accepted.

```sh
snaphop-maps list-invitations
snaphop-maps revoke-invitation INVITATION_ID
snaphop-maps list-members
snaphop-maps remove-member USER_ID --yes
```

- `list-invitations` lists the invitations not yet accepted, with each one's `id`; their links are not shown
  again. `revoke-invitation` stops one, so its link no longer works.
- `list-members` lists everyone in the workspace, you included, with each one's `userId` and role.
- `remove-member` removes a person at once. Ask the user first, and pass `--yes` only once they have agreed. To
  change someone's role, remove them and invite them again.

## Exit statuses and errors

| Status | Meaning | What to do |
| ------ | ------- | ---------- |
| 0 | Done. | Read stdout. |
| 1 | The CLI could not do its own part, such as reading the credentials file. Nothing was sent. | Follow `hint`. |
| 2 | The command line is wrong. Nothing was sent. | Fix it as `error.message` says. |
| 3 | The service refused and changed nothing. | Act on `error.code` and `hint`. |
| 4 | The exchange failed. | If `error.outcomeKnown` is not true, the request may have been carried out. Follow `hint` before repeating. |
| 5 | The map was saved, but publishing it was refused. | stdout holds the map, with `publicationError`. |
| 6 | A new key was issued but not kept. | The key on stdout is its only copy. This once, give it to the user to keep somewhere safe, such as a password manager, and fix what `error.message` names. |
| 7 | The command did its part, but stdout could not take the answer. | `hint` says what became of it, such as whether a new key is kept. Do not repeat a change before checking it. |

Refusals you will meet:

- `MAP_INVALID`: `error.fields` names each refused field by its path, such as `markers[3].position`. Swapped
  coordinates are the usual cause.
- `MAP_NOT_FOUND`: the id is wrong or the map was withdrawn. Run `list-maps`.
- `RELEASE_UNAVAILABLE`: that release cannot be made live. Run `list-releases`. A map never published has none.
- `DRAFT_CHANGED`: run `get-map` again and redo the change.
- `TOO_MANY_REQUESTS`: wait and try again later.
- `MAP_LIMIT_REACHED`: the workspace is full. Offer to withdraw a map the user no longer needs.
- `PEOPLE_LIMIT_REACHED`: the workspace holds as many people as it may. Revoke an invitation, or, with the
  user's agreement, remove someone.
- `ALREADY_A_MEMBER`: that address has joined already and needs no invitation. Run `list-members`.
- `INVITATION_INVALID`: give a whole email address and a role of `ADMIN`, `EDITOR` or `VIEWER`.
- `INVITATION_NOT_FOUND` or `MEMBER_NOT_FOUND`: the id is wrong, or the invitation was accepted, revoked or
  replaced. Run `list-invitations` or `list-members`.
- `REFUSED`: the service refused without a code of its own. `error.detail` holds what it said.
- `API_KEY_INVALID`: the key is unknown, expired or revoked. Check `snaphop-maps credentials`. If `hint` says another key is
  kept, use that one. Only if there is no newer key, register again with `--overwrite`, which starts a new account
  and replaces the kept key.
- `API_MOVED`: SnapHop Maps moved behind the control plane, and its API keys no longer work. Do not register
  again. Ask the user for a SnapHop API token, as `hint` and [With a SnapHop API token](#with-a-snaphop-api-token) say.
- `MOVED_TO_DASHBOARD` (exit 2): that command has no tool behind the control plane, and nothing was sent. Tell the
  user what to do on https://dash.snaphop.ai, as `hint` says.
- `SCOPE_DENIED` or `WORKSPACE_FORBIDDEN`: the token cannot reach SnapHop Maps in its workspace, or the workspace
  does not have SnapHop Maps. Ask the user to check on https://dash.snaphop.ai, and for a token with
  `maps:workspace:write`.
- An error with `correlationId` names the request to SnapHop: give it to the user when you report a failure.
- `HTTP_401` (exit 4) is a refusal from something other than the service, such as a proxy. It says nothing about the
  key: never register again or replace the key because of it. Check `--url` and try again.

Never repeat `create-map` after a failed exchange without first running `list-maps` and looking for the map by name.
Otherwise the user may end up with two maps.

## More

- `snaphop-maps get-account` shows the account the key belongs to: its workspace, role and what the role permits.
  `snaphop-maps list-activity` lists the workspace's events of the last month, such as publications, rollbacks and
  withdrawals, and who did them, under `events`, newest first. It pages the same way as `list-maps`.
- `snaphop-maps help COMMAND` explains one command, and `snaphop-maps schema` describes every command as JSON.
- `snaphop-maps guide` returns the service's own instructions and limits.
- `snaphop-maps tools` lists the service's tools, and `snaphop-maps call TOOL --args JSON` calls any of them.
- `snaphop-maps skill` prints this skill. `snaphop-maps skill install --client NAME` installs it for Claude Code,
  Codex, Gemini CLI, Grok Build, Cursor or `agents`, and `snaphop-maps skill pack` builds a zip to upload.
- `snaphop-maps ping` checks the service answers.
- Without a shell, the same service is an MCP server at https://maps.snaphop.ai/mcp, or, behind the control plane,
  at https://mcp.snaphop.ai/maps with a SnapHop API token.
