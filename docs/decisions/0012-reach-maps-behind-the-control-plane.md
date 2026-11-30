# 0012 — Reach SnapHop Maps behind the control plane with an API token

Accepted 2026-11-30. Builds on [0001](0001-call-the-mcp-server-for-parity.md) and
[0004](0004-send-a-key-only-to-its-service.md).

## Context

SnapHop Maps is moving behind SnapHop's control plane (snaphop-maps ADR 0068). After the switch:

- Its MCP server is at `https://mcp.snaphop.ai/maps`. It takes only a control plane API token, `sh_` and the rest,
  which a workspace's owner or admin creates on `https://dash.snaphop.ai`. The token belongs to one workspace and
  decides it, so no tool takes a workspace or an `apiKey` argument. The control plane refuses any request that
  carries an `Origin` header.
- `https://maps.snaphop.ai/mcp`, and every `/api/` path there, answer 410 with the error code `API_MOVED`, the same
  with or without a key. They never redirect, and no SnapHop Maps API key works any more.
- `register_agent`, `replace_key`, `invite_person`, `remove_member`, `list_members`, `list_invitations`,
  `revoke_invitation` and `get_account` are gone. Accounts, members, invitations and tokens are the control plane's.

The switch waits on work in other repositories and on the owner's go-ahead. Until then, `https://maps.snaphop.ai`
works as it does today, and `https://mcp.snaphop.ai/maps` serves nothing. The CLI speaks only MCP (ADR 0001), so it
must be ready before the switch and must not break anyone before it.

## Decision

**The CLI takes a control plane API token from `$SNAPHOP_TOKEN`, and the token chooses the new service.**

- **The token.** `$SNAPHOP_TOKEN` is sent as an `Authorization` bearer header, after `--api-key` and before
  `$SNAPHOP_MAPS_API_KEY` and the credentials file. As ADR 0004 binds the environment's key, the token is only sent
  to the service the environment names for it: `$SNAPHOP_MAPS_URL`, or `https://mcp.snaphop.ai/maps` when that is
  not set. `--url` alone never sends it elsewhere, and it never goes to `maps.snaphop.ai`, whatever the address's
  case, port, path or trailing dot, since that host takes no token: with `$SNAPHOP_MAPS_URL` still naming it, the
  SnapHop Maps API key is sent there instead.
- **A stack-wide variable, bound to this CLI's service.** A SnapHop API token belongs to a workspace, not to a
  product, and other SnapHop command lines may read `$SNAPHOP_TOKEN` too. This CLI still binds it to SnapHop Maps'
  own setting, `$SNAPHOP_MAPS_URL`, as ADR 0004 binds the environment's key: the environment, not the command line,
  says where the token may go. A token for a workspace without SnapHop Maps, or without its scopes, is refused by
  the control plane with `SCOPE_DENIED`.
- **`--api-key` follows the same service.** With `$SNAPHOP_TOKEN` set, the default service is
  `https://mcp.snaphop.ai/maps` for `--api-key` too, so a SnapHop Maps API key given there is refused by the control
  plane. To use one with `https://maps.snaphop.ai`, unset `$SNAPHOP_TOKEN` or name that service. It is redacted from every error and warning, as is anything shaped
  like a control plane token, `sh_`, eight characters, `_` and 43 more. `--api-key` takes a token too.
- **The default service.** With `$SNAPHOP_TOKEN` set, and neither `--url` nor `$SNAPHOP_MAPS_URL`, commands go to
  `https://mcp.snaphop.ai/maps`. Without it, the default stays `https://maps.snaphop.ai`. A token works only on
  the new service, and a SnapHop Maps API key only on the old one, so the credential decides. Nobody who has not
  set the variable sees any change before the switch.
- **The endpoint.** An address with a path, such as `https://mcp.snaphop.ai/maps`, is the MCP server itself. A
  bare address is a SnapHop Maps plane, whose MCP server is at `/mcp`, as before.
- **No Origin.** The CLI sends no `Origin` header, to either service. A test fails if any request carries one.
- **Tools that moved.** Behind the control plane, which is to say at its address or at the service
  `$SNAPHOP_TOKEN` is for, the commands for the eight tools that moved are refused before anything is sent, with
  `MOVED_TO_DASHBOARD` and exit status 2. The hint says what to do on `https://dash.snaphop.ai` instead. Any other
  server that answers `UNKNOWN_TOOL` for one of them gets the same hint. The commands stay in the table, marked
  `legacyOnly` in `schema`, because they still work at `https://maps.snaphop.ai` until the switch.
  `TestTheMovedToolsLeaveThePlatformsTools` holds the list to the tools ADR 0068 leaves.
- **`API_MOVED`.** A 410 whose body is the service's own `API_MOVED` error is a refusal: exit status 3, the
  service's message, `detail` with the new MCP address and where tokens are made, and a hint to create a token on
  the dashboard, set `$SNAPHOP_TOKEN` and leave out `--url` and an old `$SNAPHOP_MAPS_URL`. The CLI does not repeat
  the request at the new address by itself. The key it holds is a SnapHop Maps key, which the new service refuses,
  and sending a key to an address the answer named is the redirect ADR 0004 and the service both forbid.
- **The control plane's refusals.** Only its `TOKEN_INVALID` and `TOKEN_REQUIRED` 401s are about the token: the
  first is `API_KEY_INVALID`, as from SnapHop Maps, and both say to create a new token, not to register, with exit
  status 3. Any other 401 behind the control plane, such as SnapHop Maps' `ASSERTION_EXPIRED`, `ASSERTION_INVALID`,
  `ASSERTION_MISMATCH` or `ASSERTION_REPLAYED` when it refuses the control plane's assertion, is the request's,
  not the token's: it keeps its code, with exit status 4, `outcomeKnown` true and a hint to try again and report it
  if it repeats. `SCOPE_DENIED` and `WORKSPACE_FORBIDDEN` are refusals, exit status 3, whose hint names the scopes
  SnapHop Maps takes, `maps:workspace:read` and `maps:workspace:write`, and says the workspace may not have
  SnapHop Maps. `SIGNING_UNAVAILABLE` and `UPSTREAM_BUSY` (503) are refusals before the request was forwarded, so
  `outcomeKnown` is true. Behind the control plane, every hint that names an address names
  `https://mcp.snaphop.ai/maps`.
- **Correlation.** An error carries the answer's `X-SnapHop-Correlation-Id` as `correlationId`, for a report.
- **Discovery.** `tools`, `guide` and `ping` send the token to the service behind the control plane, which answers
  nothing without one. To a SnapHop Maps plane they still send no key.

## Left out

- **Making `https://mcp.snaphop.ai/maps` the default now.** Before the switch it serves nothing, so every current
  user would fail. With the token choosing the service, a later release can make it the default for everyone once
  the switch is live, and drop the commands that moved, with `tools.json` refreshed from the service then.
- **Keeping a token in the credentials file.** Only `register-agent` and `replace-key` write the file, and both go
  away. A command that reads a token from standard input and keeps it is a separate change, if agents need one.
- **Telling a token from a SnapHop Maps key by its shape**, to choose a service. Both start `sh_`, and a choice of
  host made from a secret's spelling is fragile. The variable says what the user meant.

## Consequences

- Before the switch, nothing changes for anyone who has not set `$SNAPHOP_TOKEN`. This change can be released then.
- After the switch, a command with a SnapHop Maps key gets `API_MOVED` and is told exactly what to do. A command
  with `$SNAPHOP_TOKEN` set works without other configuration.
- An address with a path that was a SnapHop Maps plane behind a prefix, `https://example.com/maps`, is now taken as
  the MCP server itself. SnapHop Maps is served at the root of its host, so this is not expected to affect anyone.
  Such a plane is given as `https://example.com/maps/mcp`.
