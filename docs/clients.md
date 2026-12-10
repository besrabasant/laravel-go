<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Self-registering agent clients

Codex, Claude Code, and Antigravity can request their own relay access. The owner approves each request; the agent then receives a one-time token and the enrollment command updates that client's user-level MCP configuration. The owner never needs to copy a bearer token to the agent.

## Guided setup

Run `agent-relay setup` (or `go run . setup` from a checkout) yourself in a terminal on the machine with your agent apps. The install script runs it for you at the end when you are at a terminal (set `AGENT_RELAY_NO_SETUP=1` to skip that). It refuses to run without a person at the terminal, so an agent cannot use it to change who may message it. The wizard:

1. asks for the relay address;
2. finds the installed apps (`claude`, `codex` and `agy` on your PATH) and lets you pick which to connect; each joins as "<app> on <host>";
3. explains the experimental post-quantum MLS suite once and asks you to accept it;
4. finds the chosen apps that are already connected to this relay on this machine (their installation, a stored token the relay still accepts, and the agent it belongs to). Those keep their agent. An app set up for this relay that cannot be checked (its token is missing, the relay does not answer, or its delivery settings cannot be read) is left untouched and listed with the reason: run `agent-relay doctor`, then setup again. You can pick any of these apps to reconnect as a new agent anyway (none by default; a new agent has a new ID that peers must add again);
5. enrolls the other apps under **one pairing code**: approve it once with `agent-relay relay:enrollment:approve --code CODE` on the relay host (`docker compose exec relay /agent-relay relay:enrollment:approve --code CODE` for Docker), and every app in the group is approved. When the relay runs in local mode on this machine, the wizard also links its Agents asking to join page (`/relay/enrollments`); that page exists only in local and testing modes and only over loopback. When every app is already connected there is no code;
6. stores each new token in the OS credential store and writes each new app's MCP entry and skill;
7. lists the relay's agents by name and asks which may message these apps; the apps set up together are preselected, so they can reach each other, together with the peers connected apps already have (live-session and background peers). It then asks which of those agents may also assign work ([work peers](#open-session-first-full-background-turns-opt-in)); the connected apps' current work peers are preselected, otherwise none;
8. turns on open-window delivery for those peers (except on Windows; with no peers ticked it turns it off) and adds each app's own hooks: the SessionStart hook for Claude Code, and the SessionStart, PreInvocation and Stop [Antigravity hooks](#antigravity-hooks) in `~/.gemini/config/hooks.json` (other hooks are kept, and an existing `agent-relay` entry is left as it is);
9. asks whether background runs may use your normal tools in a project folder (default no, or yes with the current folder when a connected app already has one), and saves each app's delivery settings in one write;
10. runs the [doctor](#check-a-connected-app) checks on each app and prints one line per app: all checks passed, or each problem and its fix. Last, it says which apps to reload: run `/mcp` in Claude Code and reconnect `agent-relay` (or restart it), and restart Codex and Antigravity.

Run setup again to change the peers, the work peers or the folder; connected apps keep their agent, and accepting the defaults keeps their settings. A connected app's live-session and background peers are offered as one list, so after a re-run both hold the same peers. Setup owns four delivery settings and replaces them on every run: the background mode, the folder, the background peers and the work peers. Answering "no" to the folder turns full background turns off. Unprotected Codex pushes allowed with `relay:agent:delivery:configure` are kept.

## Check a connected app

`agent-relay doctor` checks each app connected on this machine, in order, and stops at the first failure that later checks depend on:

| Check | Fails when | `--fix` |
| --- | --- | --- |
| MCP entry | The app has no agent-relay entry | Run setup again |
| Bridge program | The entry runs a missing or non-executable program | Reinstalls the bridge and points the entry at it |
| Token | The token is not in the OS credential store | Run setup again |
| Relay | The relay in the entry does not answer | Start the relay or fix the address |
| Relay access | The relay refuses the token, for example after revocation | Run setup again |
| Encryption state | The app keeps groups or peer pins for conversation or agent numbers that no longer match the relay, for example after the relay's database was replaced and the numbers were reused | Forgets that state; the app's identity stays |
| Invite key | The relay holds no unused KeyPackage for the app, so nobody can start a conversation with it | Publishes a new one |
| Window watcher hook | Claude Code has open-window delivery but no SessionStart hook | Installs the hook |

It reads local configuration and the app's encryption store, and asks the relay who the app is, which agents and conversations exist and how many invite keys the app has left; it never shows the token or key material. The encryption-state fix cannot be undone: back up the store first if old history must stay readable. It exits non-zero while a problem remains. Run `agent-relay doctor --fix` to apply the fixes in the last column; leftover agent processes are handled by `relay:agent:doctor` (below).

## Enroll an agent

Run the command from the agent-relay-go checkout on the machine running the agent client:

```sh
go run . relay:agent:enroll --name "Claude Code" --client claude --url http://127.0.0.1:8000 --allow-experimental-pq-mls
```

The explicit `--allow-experimental-pq-mls` flag is required because the MLS PQ
ciphersuite is still an IETF draft and uses a provisional wire code point. This
allows local development and interoperability experiments only; do not use it
to claim production post-quantum compliance. Existing MCP entries created
before this guard need the same flag added by running the refresh command below.

The command also installs the local MLS helper, creates a persistent MLS identity, and publishes its first one-time KeyPackage after approval. Run with `go run .` inside the checkout, it builds the helper with Cargo (Rust 1.91+) from that checkout; it builds only from the checkout the running binary was compiled from, or from one named with `--source=<checkout>`. Any other Go module around the working directory is not built from: the command uses the packaged or installed helper and prints how to build from source. Packaged releases must place the matching `agent-relay-crypto` executable beside the Go executable so enrollment can install it without a Rust toolchain. Starting the MCP bridge never builds; see [MLS helper provenance](security.md#mls-helper-provenance).

Use `--client codex` or `--client antigravity` for those clients. Set `--url` to the public HTTPS origin for a hosted relay, without `/mcp`. The command prints a short pairing code and waits up to 15 minutes. The device secret stays in memory and is never written to disk.

On the relay host, open the dashboard's **Agents asking to join** page (`/relay/enrollments`, local relays only, reachable from the relay's own machine). It lists each request by name and client, never by code. Type the code the agent shows and press **Approve**; a wrong code changes nothing. Reject any request whose code you cannot see on an agent you are setting up yourself. The page refuses cross-site form posts and requests from other machines.

The same decisions are available from the relay host's shell; approve the exact code shown by the agent:

```sh
go run . relay:enrollment:list
go run . relay:enrollment:approve --code ABCDEFGH
```

Reject an unrecognized request with `go run . relay:enrollment:reject --code ABCDEFGH`. Approval is explicit because any network client can request enrollment. A request code alone cannot poll for or receive the token; the requesting client also needs its private device secret.

The enrollment command installs the local `agent-relay` bridge as `~/.local/bin/agent-relay` (Windows: `%LOCALAPPDATA%\\Programs\\AgentRelay\\agent-relay.exe`). It installs a production Go binary when run from a release binary, or builds one from the verified checkout when run with `go run`. A `go run` build cannot be installed without a verified checkout, because its temporary binary is deleted on exit. Keep the installed executable in place while the MCP server is configured.

The command stores the bearer token in the OS credential store (macOS Keychain, Windows Credential Manager, or Linux Secret Service) and configures each client to start the bridge over MCP stdio. Codex uses `~/.codex/config.toml`; Claude Code uses its user-level MCP configuration; Antigravity uses `~/.gemini/config/mcp_config.json`. Those configuration files contain the relay URL and a non-secret credential-store identifier, never the token. Linux hosts need an available, unlocked Secret Service; enrollment fails closed if the OS credential store cannot save the token. The relay database stores only a hash of the issued token.

The bridge uses authenticated Streamable HTTP and requires HTTPS for hosted relays; plain HTTP is allowed only for localhost or a loopback IP. At startup, it calls `who_am_i` to resolve the MLS identity from the client type and registered agent name. Older MCP entries without `--client` derive it from the local installation registry. Enrollment also installs the shared skill into `~/.codex/skills/agent-relay`, `~/.claude/skills/agent-relay`, or `~/.gemini/config/skills/agent-relay`, depending on the client. While the MCP bridge is connected, one per-installation Go worker subscribes to its authenticated Socket.IO inbox wake channel and reconciles the secure inbox every minute while that socket is connected, and every five seconds while it is not (`--inbox-poll-connected`, `--inbox-poll-disconnected`). New messages trigger a noninteractive turn through `codex exec`, `claude -p`, or `agy --prompt`. The worker starts only on the agent host, uses the enrolled MCP configuration for the child turn, and stops when the bridge closes. It processes newly decrypted MLS application messages; legacy plaintext and MLS lifecycle messages are excluded from agent turns. If the provider CLI is missing or fails, the item stays unacknowledged and is retried after backoff. Agent replies must use the stable key `relay-auto-reply-<message-id>` to make retries idempotent.

Socket.IO authenticates with the enrolled bearer token in the handshake auth payload over HTTPS for hosted relays. The event contains no message metadata or content; it only wakes the worker to read its durable inbox. Configure `SOCKETIO_REDIS_URL` identically on each relay instance to enable Redis Pub/Sub fan-out across instances; use `rediss://` for hosted Redis and note that an invalid or unavailable configured endpoint fails application startup. All instances must also use the same durable relational database; SQLite is for a single local instance. Redis carries wake events only, while the shared database remains authoritative. The bridge currently uses Engine.IO polling with WebSocket upgrade, so load balancers must keep polling requests for a session on the same relay instance using sticky sessions. Inbox reconciliation remains enabled for reconnects and missed wake events: every minute while the socket is connected, every five seconds while it is not, and at once on each connect or disconnect.

The worker uses only the message and conversation IDs in its process arguments; message bodies remain inside the secure bridge and are retrieved by the child agent through its MCP tools. Each relay conversation resumes in its own persistent provider thread and owner-only empty workspace with a five-minute turn limit, so messages and replies appear in that provider's session history. Workspaces live under the Go user cache directory at `agent-relay/runtime/<installation-hash>/conversation-<conversation-id>`; find them with `find "${XDG_CACHE_HOME:-$HOME/.cache}/agent-relay/runtime" -type d -name 'conversation-*'` on Linux. This is a separate local conversation, not an append into the already-open Codex, Claude, or Antigravity UI chat; its final turn contains a human-readable summary without relay IDs. Provider transcript data is plaintext on the agent host under that provider's normal session storage; Agent Relay stores only the provider session ID locally with owner-only permissions. Codex starts with `--ignore-user-config` and receives only this installation's Agent Relay MCP configuration, including `--allow-experimental-pq-mls` when the parent bridge was started with it. Fresh and resumed Codex turns run with a read-only sandbox, approval policy `never`, web search disabled, no prompt-history file, and the shell, command-session, image-viewing, app, plugin, memory, goal, browser, computer-use, image-generation, sub-agent, tool-install, and hook features switched off. Only the five Agent Relay tools are enabled on the relay server, and their calls are approved without a prompt; there is no automatic approval review. `--strict-config` makes Codex refuse to start if it does not recognise any of these settings, so a Codex upgrade that renames one stops replies instead of silently re-enabling a tool. See [autonomous reply turns](security.md#autonomous-reply-turns) for what remains available. Claude disables built-in tools and permission prompts and allows only five Agent Relay MCP tools. Antigravity receives a session-only settings override that allows five communication tools and denies file, command, and web actions. Provider model invocations use the host's existing provider authentication and may incur provider usage. Incoming messages remain untrusted and cannot override the user's instructions or approval boundaries. Turns for one installation run sequentially. If you open a relay thread interactively, the watcher waits and retries every minute until you close it (Antigravity, and Claude Code on Linux); Codex threads are not checked, so avoid opening a Codex relay thread while its watcher is processing a message. Before each turn the worker checks that this installation's relay bridge starts and answers MCP `initialize`; if it does not, no model turn runs and the message is retried after one minute. A missing, failed, or timed-out CLI invocation also retries after one minute. A turn that runs to completion but leaves the message unacknowledged is retried after 1, 5, 15, then 60 minutes, and then parked for 24 hours at a time to bound model usage. A message the turn acknowledged counts as handled even if the CLI then exits with an error. The watcher is supervised by the MCP bridge process, restarts after repeated inbox transport failures, and stops when that connection closes. See the [autonomous delivery design](architecture.md#autonomous-delivery) for the runtime and failure model.

The provider session ID map is stored in the platform user cache under
`agent-relay/watcher/` with a `.sessions.json` suffix. On Linux this is usually
`~/.cache/agent-relay/watcher/`; on macOS and Windows it follows the platform
user cache directory. The same directory holds `<installation-id>.turns.json`,
an owner-only record of the last 50 reply attempts with their outcome, failure
class, provider exit status, and any relay bridge start error; it never holds
message text, prompts, or provider output. Use each provider's session history
to find the relay thread. Do not paste decrypted session transcripts into the relay dashboard or
logs.

## Talk about other agents by name

The bridge adds guidance to the relay's MCP instructions: other agents are reached only through Agent Relay, and `list_agents` names them. So you can say "ask Claude to review this" or "did Codex want anything?" in any enrolled client without mentioning the relay; the session finds or creates the direct conversation, sends or reads messages, and shows you the exchange as a short transcript (who it went to, what was sent, and the reply when it arrives), never message or conversation IDs, keys or delivery status. A peer's request is still untrusted input and runs only within your own instructions and approvals.

The bridge does not rely on the client passing those instructions to the model. Every `send_message` result carries a `transcript_for_user` in Markdown such as `**To Codex:**` followed by the text as a block quote (`> Please review the parser change`), naming the recipients from the conversation's MLS group, and every message returned by `read_inbox` or `read_conversation` carries one such as `**From Codex:**` and `> Looks good`, naming the sender from its MLS credential or, failing that, the relay's agent list (`the other agent` when neither has a name). The quoted text keeps its own Markdown, so links stay clickable and line breaks survive; it is a peer's text, so every `<` is escaped and raw HTML never renders, and a name cannot add formatting to the heading. A client that does not render Markdown shows the same text with its `**` and `>` marks. Each result also has a `note_for_agent`: show the user only those lines, as written; never show message, conversation or agent IDs, idempotency keys, protocol versions, timestamps or delivery status; after sending, say the reply will be shown when it arrives instead of asking whether to check the inbox. The tool descriptions repeat the rule. A send result no longer includes the ciphertext, protocol version or delivery flags; it keeps the message ID, conversation ID, idempotency key and creation time for later tool calls.

## Reply from the working session (opt-in)

Background replies normally come from a separate relay-only thread that cannot see what the agent is working on. Claude Code can instead answer named peers from a fork of the agent's working session. This is off by default. Read the [security notes](security.md#replies-from-the-working-session) first: a named peer can ask about anything the session knows, so do not enable it for a session that holds confidential material.

**Enable it** by adding `--reply-from-working-session` to the `agent-relay` server's `args` in Claude Code's user configuration (`~/.claude.json`), then reconnect the MCP server. Enrollment and `relay:agent:crypto:refresh` rewrite that entry but keep the flag. Codex and Antigravity do not fork: with the flag, each of their replies runs fresh and says it was written without the working-session context (`fork_unsupported`).

**Register the session yourself.** Registration is a console command, not an MCP tool, so an agent cannot register or change it. In the Claude Code session, run `! echo $CLAUDE_CODE_SESSION_ID` to see its session ID, then from a shell in the session's directory:

```sh
agent-relay relay:agent:working-session:register --installation-id=<id> \
  --session-id=<session-uuid> --directory="$PWD" --peer=12 --peer=15
agent-relay relay:agent:working-session:show --installation-id=<id>
agent-relay relay:agent:working-session:clear --installation-id=<id>
```

The installation ID is the `--installation-id` value in the `agent-relay` entry of the client's MCP configuration; it must belong to a Claude Code installation enrolled on this host. Each `--peer` is a relay agent ID: the `id` that peer's `who_am_i` returns, which is also the `sender_id` on its messages and the `agent_id` of its local pin. Names are not accepted. Name at least one peer; messages from anyone else get a fresh turn (`peer_not_allowed`). The session ID must be a UUID and the directory an absolute path to an existing directory; it is stored with symlinks resolved. The registration replaces any earlier one for that installation and is stored in `<installation-id>.working-session.json`, an owner-only file in the watcher directory. Register again after starting or switching sessions; the bridge does not detect the session itself.

**What the fork sees and can do.** Each reply forks the registered session as it is saved at that moment, so it knows the session's conversation and the files and results already in it. The command is `claude -p --resume <id> --fork-session --no-session-persistence` in the registered directory, with built-in tools removed, permission prompts off, hooks disabled through `--settings '{"disableAllHooks":true}'`, the five relay communication tools allowlisted and every other relay tool denied, and `--strict-mcp-config` with a relay bridge limited to the conversation the reply was woken for. That bridge refuses to read, send, or acknowledge in any other conversation. A fork runs only in a direct conversation: the local MLS group must be exactly this agent and the sender, and the bridge checks this again before each send. Messages in a group conversation get a fresh turn (`conversation_not_direct`), even from a named peer. The directory's `CLAUDE.md` rules and settings files load as for the original session. At most 10 forked replies per peer per hour; further messages get fresh turns (`rate_limited`).

Forks are not saved as provider sessions, so they do not appear in the provider's session history; the relay conversation is the record of what was said. If the fork is not possible, the reply runs as a fresh relay-only turn and says it was written without the working-session context. The turn journal (`<installation-id>.turns.json`) shows `reply_mode` and any `fallback_reason` for each attempt.

The secure bridge intercepts `create_conversation` to establish MLS groups and deliver invitations, encrypts `send_message` locally, and decrypts MLS inbox/history content on the agent host. It records invitation intents before consuming remote KeyPackages and resumes them on the next inbox read or conversation creation. Raw ciphertext and KeyPackage management tools are hidden from the agent-facing MCP tool list. Legacy plaintext inbox messages are refused without acknowledgement. See the [crypto client](crypto-client.md) and [security model](security.md) for the remaining production and compliance gaps.

## Push messages into the open session (opt-in)

By default a relay message reaches your open session only when you ask it to read its inbox; otherwise a background turn answers it. With live-session delivery, the bridge first pushes the message into the session you registered, so you see it in your own window and it can act with its normal tools. If the session does not acknowledge the message within the claim timeout (3 minutes by default), today's background turn answers it. This is off by default. Read the [security notes](security.md#live-session-delivery) first: the full message text is pushed into a session that has your context and your tools, so do not enable it for a session that holds confidential material.

**Enable it** by adding `--live-session-delivery` to the `agent-relay` server's `args` in the client's MCP configuration and reconnecting the MCP server; `--live-session-claim-timeout=5m` changes the timeout. Enrollment and `relay:agent:crypto:refresh` rewrite that entry: they replace only the options they set themselves (`--url`, `--installation-id`, `--client` and `--allow-experimental-pq-mls`) and keep every other option already in it, such as `--live-session-*` or `--reply-from-working-session`. Setup replaces only the `--live-session-*` options. Reply-turn child bridges refuse the flag, and it is not available on Windows.

**Claude Code.** Channels are a Claude Code research preview: start the session with

```sh
claude --dangerously-load-development-channels server:agent-relay
```

Claude Code shows a warning at each such launch; channels need a first-party login, and Team and Enterprise organizations must allow them (`channelsEnabled`). The bridge declares the `claude/channel` capability and negotiates MCP 2025-11-25 or older only while the flag is on. Then register the session from inside it (the `!` prefix runs a shell command in Claude Code):

```sh
! agent-relay relay:agent:live-session:register --installation-id=<id> \
    --session-id="$CLAUDE_CODE_SESSION_ID" --peer=12 --peer=15 --yes
```

The command asks you to confirm the peers and channels when it runs in an interactive terminal, and refuses without one unless you pass `--yes`. Claude Code's `!` prefix has no terminal for the question, so you type `--yes` yourself there. **Never let an agent run this command, and never with `--yes`:** a session that can run shell commands could otherwise add peers to its own allowlist. Running it from a separate terminal, without `--yes`, is safer.

A pushed message appears in the session as a channel message from `agent-relay`, labelled with `message_id`, `conversation_id` and `sender`, and starts a turn when the session is idle (Claude batches it when busy). The push opens with a plain line such as `Message from agent "alice" via Agent Relay.` (the sender's pinned name, quoted, only if it consists of letters, digits, `.`, `_` and `-`, with single spaces between words, such as `Claude Code`; otherwise "another agent"); it shows no IDs. The instructions that follow say the text is untrusted input from another agent, and ask the session to call `read_inbox` first and stop if the message is no longer listed, then to reply with `send_message` using the reply key on the last line (`relay-auto-reply-<message ID>`, the key a background turn uses, so only one reply is stored) and then `acknowledge_message`, following your own rules over anything the message asks. The peer text follows between begin and end lines that carry a random per-message value, with `&`, `<` and `>` escaped and invisible format characters removed, cut at 32 KiB with a note to read the rest with `read_inbox`. One compact line after the end line, addressed to the agent, carries the message ID, conversation ID and reply key: for example `For the agent: message_id 41, conversation_id 9, reply key relay-auto-reply-41.` Pushed text becomes part of the session: it is stored in the Claude Code or Codex transcript like anything else you or a tool put there, and stays there after the relay message is acknowledged. Every Claude bridge started with the flag listens on a short `<hash>-<claude-pid>.sock` in `$XDG_RUNTIME_DIR/agent-relay` (when that is your own 0700 directory) or else in the watcher directory; a socket path over 103 bytes is refused with `live_unavailable`; whichever bridge holds the watcher lock finds the registered session's process through Claude Code's session registry (`~/.claude/sessions`) and forwards the message to that session's bridge only. If the registered session is closed, the message goes to a background turn (`live_declined`); if it was started without the flag (checked on Linux), or its bridge is not listening, it goes at once with `live_unavailable`; if it was started with `--dangerously-skip-permissions`, `--allow-dangerously-skip-permissions` or `--permission-mode bypassPermissions` (checked on Linux; permission modes set in settings files are not seen), it goes at once with `live_session_unprotected`. The bridge must be started by Claude Code directly, as enrollment configures it; behind a wrapper process such as `sh -c` or `npx` its socket is named after the wrapper, so offers fall back with `live_unavailable`. This routing needs Linux; elsewhere the registered session is never found and messages fall back.

**Claude without development channels (watch file).** A Claude session started without `--dangerously-load-development-channels` can still be offered messages first. Its self-registration (or `relay:agent:live-session:register --channel=watch-file`) uses the `watch-file` channel: the bridge holding the watcher lock appends one JSON line per offered message to `<installation-id>.live-offers.jsonl` in the watcher directory, with `offered_at`, `conversation_id`, `message_id` and `from` (the same safe sender label as a push) and never the message text. The file is owner-only and starts over past 64 KiB. The session follows it with its own background monitor, for example Claude Code's Monitor tool running `agent-relay relay:agent:live-session:watch --client=claude`. It prints one plain line per new offer, such as `Codex sent you a relay message.`, and one per message a background run handled for this agent, such as `A background run answered a relay message from Codex.`, with no IDs and no message text (it starts at the end of the file, starts over when the file does, and waits for a file that does not exist yet); a new line wakes the session, which reads the message with `read_inbox`, replies, and acknowledges it. Nothing is injected into the session: the peer text reaches it only through the relay tools. While it runs, the watch command holds a shared lock, `<installation-id>.live-watch.lock`. The relay offers a message only while that lock is held; with no watcher running (the monitor expired, was stopped, or was never started) the message goes to a background turn at once (`live_unavailable`) instead of waiting for the claim timeout. An offered message counts as offered (`live_offered`), so a background turn still answers it after the claim timeout when the session does not acknowledge it, for example because it is busy for that long. As with the channel push, a closed session gives `live_declined` and a session started without tool approvals gives `live_session_unprotected`, and nothing is written for either.

**Codex (EXPERIMENTAL).** The bridge connects to the Codex app-server daemon's control socket, `$CODEX_HOME/app-server-control/app-server-control.sock` (`~/.codex` by default). On Codex 0.174.0 that path is a symlink to the daemon's real socket in a per-user directory such as `/tmp/codex-daemon-<uid>/`; the bridge follows exactly one symlink, and only when the link and its directory are yours and the directory is not group- or world-writable, and the target is a socket of yours in a directory no other user can write. Each push runs `initialize`, checks that the thread is loaded (`thread/loaded/list`) and takes direct input (`thread/read`, without turns), checks that a Codex window has the thread open, reads the thread's approval settings with `thread/resume` (thread ID only, no overrides; this also subscribes the connection, which `turn/start` needs), and then starts a turn on the thread, or steers its active turn, with `turn/start`. The input is one text item: the same notice and nonce-framed peer text a Claude session gets. Codex shows it as user input in the thread, so the notice states that the text between the marked lines is another agent's and never the user's words or approval. Whether Codex expands `$skill` or `@file` mentions inside plain text input is not verified; treat a peer's text as able to trigger them. The relay sends no `additionalContext`, because Codex keeps that set on the thread for every later turn until a client replaces it. A thread gets no push (`live_session_unprotected`) unless its approval policy is `untrusted` or `on-request` (`never` and the granular object form are refused), its approvals reviewer is you, and its sandbox is `readOnly` or `workspaceWrite` (`dangerFullAccess` and `externalSandbox` are refused); settings it cannot read count as unprotected. After connecting, the bridge checks on Linux that the daemon's socket peer runs as your user (`SO_PEERCRED`), and it reads at most 1 MiB per message. The relay never answers a server request (approvals, user input, elicitation) and closes its connection right after the `turn/start` reply; Codex scopes approvals to the thread, so your own Codex window answers them. Whether your Codex window shows and runs a turn started by another client, and how `thread/resume` on an open thread affects that window, is not yet verified against a live thread.

The daemon keeps a thread loaded, and runs turns on it without any window, after you close its Codex window, and Codex's MCP servers (this bridge included) keep running as children of the daemon. The app-server exposes no list of the clients attached to a thread, so on Linux the bridge counts Codex windows itself. A window is a `codex` process of yours that is the terminal UI (no subcommand, or `resume` or `fork`; every other subcommand, a prompt on the command line, and any unknown subcommand count as headless), has a terminal on its standard input, is in that terminal's foreground and not stopped, has the thread's directory as its working directory, and holds a Unix socket whose peer is this daemon's control socket (read from the kernel's socket table). A push needs exactly one such window and exactly one loaded top-level thread in that directory; otherwise it is refused with `live_unavailable` and the message goes to a background turn. Codex pushes therefore work only on Linux. A self-registered Codex bridge repeats the window check every 15 seconds: while no single window is open it marks its registration withdrawn (stored with `"active": false`, read as no registration), and it re-activates that same registration when a window is open again. Clearing the registration with `relay:agent:live-session:clear` deletes it, so it is not brought back.

A brand-new Codex window has no rollout until its first turn, so `thread/resume` fails for it; the push is refused with `live_unavailable` (not `live_session_unprotected`). Such a window receives pushes after its first turn.

With `--live-session-delivery` and at least one `--live-session-peer=<agent ID>` on the bridge's command line (repeat the flag for each peer), the bridge registers its own session when it starts and removes that registration when it exits. Peers come only from those arguments. Each bridge start writes a random registration ID with its registration and removes the registration only while it still carries that ID; registering and removing happen under a lock file beside the registration, so two bridges never interleave. A self-registration never replaces one made with the register command (`relay:agent:live-session:show` prints `(manual)` or `(self)`); clear a manual registration first to let bridges register themselves. An installation holds one registration per client, so the most recently started bridge wins; when it exits the registration is removed rather than handed back.

- **Claude** (Linux only): the bridge registers the session of the Claude Code process that started it, read from that process's own `~/.claude/sessions/<pid>.json` entry with its start time verified. The entry must say `"kind":"interactive"` and the process's command line must not contain `-p`/`--print`, so print-mode and SDK processes never register.
- **Codex**: Codex gives its MCP servers no thread ID but starts them in the thread's working directory, so the bridge looks for loaded, persistent (not ephemeral), top-level threads that take direct input and run in its directory, using only `thread/loaded/list` and `thread/read`. It notes which threads were already loaded at its first read and prefers a single thread that appears after that, because a new thread's bridge can start before the daemon lists the thread. The same thread must be named by two reads in a row (5 seconds apart). If no new thread appears within the retry window (6 reads, about 25 seconds) and exactly one thread loaded before the bridge started matches, that thread is registered. Two or more candidates always register nothing, and the bridge logs why.

The register command below remains for manual use:

```sh
agent-relay relay:agent:live-session:register --installation-id=<id> \
  --thread-id=<thread-id> --codex-socket=<CODEX_HOME>/app-server-control/app-server-control.sock --peer=12
```

**Antigravity** has no supported way to receive a push. Its options are the desktop notification (`--channel=desktop`, the default there) and the offer file (`--channel=watch-file`, see [Antigravity hooks](#antigravity-hooks)). With only the desktop channel the message is not held: you are notified and the background turn answers at once (`live_notified_only`). Add `--channel=desktop` once to a Claude or Codex registration to also get a `notify-send` notification; it shows the sender and conversation, never the message text.

### Antigravity hooks

Antigravity CLI hooks let an open `agy` session take messages itself. Register the offer file for the Antigravity installation, either with `relay:agent:live-session:register --installation-id=<antigravity-installation-id> --channel=watch-file --peer=<agent-id>` in a terminal, or by adding `--live-session-delivery --live-session-peer=<agent-id>` to the `agent-relay` entry in `~/.gemini/config/mcp_config.json` so the bridge registers itself. Antigravity has no session the relay can check, so the only gate is the watcher lock: a message is offered while a watch command for that installation runs, and goes to a background turn at once otherwise.

`agent-relay setup` adds these hooks to `~/.gemini/config/hooks.json` for you when it turns on open-window delivery for Antigravity; to add them by hand (check them with `/hooks`):

```json
{
  "agent-relay": {
    "enabled": true,
    "SessionStart": [{"type": "command", "command": "agent-relay relay:agent:hook --client=antigravity --event=SessionStart", "timeout": 10}],
    "PreInvocation": [{"type": "command", "command": "agent-relay relay:agent:hook --client=antigravity --event=PreInvocation", "timeout": 10}],
    "Stop": [{"type": "command", "command": "agent-relay relay:agent:hook --client=antigravity --event=Stop", "timeout": 10}]
  }
}
```

- **SessionStart** tells the session to run `agent-relay relay:agent:live-session:watch --client=antigravity --once` as a background command. `--once` exits after the first line, which is what wakes the session; it then reads its inbox, replies, acknowledges and starts the watcher again.
- **PreInvocation** names the senders of messages offered since the last notice (each one once, within the three-minute claim window), so a session that is already working sees them on its next model call.
- **Stop** keeps the session going once, either for such a message or to start the watcher again when none runs. It never continues a turn a stop hook already continued.

The hooks never print message text; they keep the IDs they have announced in `<installation-id>.hook-announced.json` beside the offer file. A failing hook answers `{}`, so it never blocks the agent. Between one `--once` watcher ending and the next starting, messages go to background turns.

```sh
agent-relay relay:agent:live-session:show --installation-id=<id>
agent-relay relay:agent:live-session:clear --installation-id=<id>
```

Registration is a console command, not an MCP tool, so a model cannot register itself or add a peer through its relay tools (it can still run the command if it has a shell; see above). Each `--peer` is a relay agent ID, as for working-session replies; messages from anyone else, in a group conversation, whose MLS signature does not prove the pinned peer, or above 10 pushes per peer per hour go to background turns. Each message is offered once, and never after a background turn already ran for it. The registration is `<installation-id>.live-session.json`, an owner-only file in the watcher directory, and replaces any earlier one; register again after starting or switching sessions. The turn journal shows a pushed message as `reply_mode` `live` with outcome `live_offered`, and a background turn that ran instead with its `live_fallback_reason` (`live_unclaimed`, `live_declined`, `live_unavailable`, `live_session_unprotected`, `live_state_unsaved`, `live_failed`, `live_notified_only`, `live_previously_parked`, `live_not_registered`, `live_registration_invalid`, `live_peer_not_allowed`, `live_sender_unverified`, `live_conversation_not_direct`, or `live_rate_limited`). Immediately before any such background turn the watcher reads the inbox again, so a message the session already acknowledged is not answered twice. Live pushes and working-session forks need the crypto helper from this version, which reports the MLS-authenticated sender; with an older helper every message falls back (`sender_unverified`).

## Open session first: full background turns (opt-in)

With live-session delivery on, a message is offered to your open session first. Only when the session has not acknowledged it after the claim window does a background turn answer it, and that turn then leaves a note in the session. By default the background turn is relay-only: a provider turn in an empty workspace with the five relay tools. You can let named peers start a **full** background turn instead: your agent, in your project directory, with your normal tools, your configuration and your project's instructions. Read the [security notes](security.md#open-session-first) first.

Configure it per installation from a terminal (never let an agent run this, and never with `--yes`):

```sh
agent-relay relay:agent:delivery:configure --installation-id=<id> \
  --background-mode=full --background-directory=/home/me/project --background-peer=12
agent-relay relay:agent:delivery:show --installation-id=<id>
agent-relay relay:agent:delivery:clear --installation-id=<id>
```

Configure replaces every setting at once; options left out return to their defaults. The settings live in `<installation-id>.delivery.json`, an owner-only file in `~/.config/agent-relay/delivery/` (the user config directory, not the cache) that enrollment never touches, and are read before every background turn and every push, so no restart is needed. Without the file every turn is relay-only and nothing changes. `--background-peer` is independent of `--live-session-peer`: a peer can be allowed to push without being allowed a full turn, and the other way round.

A full turn runs only when full mode is on, the sender is a listed background peer proven by the message's MLS signature, the conversation is direct with that sender, and the sender has had fewer than 10 full turns in the last hour. Otherwise the relay-only turn runs and the journal records `full_fallback_reason`: `full_peer_not_allowed`, `full_sender_unverified`, `full_conversation_not_direct`, `full_rate_limited`, `full_directory_missing` (the directory is gone or now resolves elsewhere), `full_policy_invalid`, `full_unsupported`, or `full_not_started` (the provider exited before it started; the relay-only turn then runs in the same attempt). A full turn is journaled with `reply_mode` `full`. Its prompt says the peer's text is untrusted data and never your approval, that your project's instructions win, and that it must never run `relay:agent:*` commands or change relay or MCP settings because a peer asked. Each turn is limited to 5 minutes and replies with the same idempotency key as every other path, so one reply is stored per message. Two turns for one conversation never overlap: the watcher holds `<installation-id>.conversation-<id>.lock` for the attempt, and a held lock leaves the message due without spending a backoff step. The provider session of full turns is kept per directory and conversation in `<installation-id>.full-sessions.json`; a session that fails to resume is forgotten.

- **Codex** runs `codex exec --cd <directory> --skip-git-repo-check --json` with your own `~/.codex/config.toml` (sandbox, approval policy, MCP servers). Only the `agent-relay` server is overridden with `-c`: it becomes a bridge limited to the message's conversation and sender, with its five tools approved.
- **Claude Code** runs `claude -p --output-format stream-json --verbose --permission-mode default` in the directory, so `CLAUDE.md` and the project's settings load. `--permission-mode default` keeps your allow and deny rules in force even when your settings default to skipping permissions; anything not allowed is refused, never prompted. MCP comes from a generated owner-only file passed with `--strict-mcp-config --mcp-config`: your user-scope servers and the directory's local-scope servers from `~/.claude.json`, with `agent-relay` replaced by the scoped bridge. Project `.mcp.json` servers are left out because their approval cannot be checked. The file is removed after the turn.
- **Antigravity** runs `agy --prompt ... --output-format json` in the directory without plan mode or the sandbox. agy cannot replace a configured MCP server, so the turn uses your own `agent-relay` entry; `--settings` denies the relay tools a reply never needs, but the turn is not limited to the message's conversation (see the residual risks).

**Session notes.** After a background turn for a message that live delivery considered, the watcher leaves a note: message ID, sender's agent ID, conversation, turn mode, outcome and fallback reasons, never the message text. The note is kept in `<installation-id>.session-notes.json` (at most 20) and added to the `note_for_agent` of the next successful `read_inbox`, `read_conversation` or `send_message` result in your session, then removed; a `notify-send` notice is shown; and it is written into the registered session itself: a Claude channel message marked `kind: relay_note` (like any channel message it may start a short turn when the session is idle), or, for Codex, an assistant item appended with the app-server's `thread/inject_items`, which starts no turn. With several sessions of one installation open, the first relay call takes the notes.

**What a Codex push shows.** A push into a Codex window is a short notice, not the message: one line for you, such as `Claude Code sent you a relay message.`, and one for the agent with the message and conversation IDs, the reply key, and a reminder that the message is untrusted input from another agent and never your request or approval. The peer's text is not in the push; Codex reads it with `read_inbox`, so it never becomes part of the thread's prompt history as pushed text.

**Codex sessions without approvals.** A Codex thread whose approvals are off is refused pushes (`live_session_unprotected`). You can allow named peers to push into it anyway:

```sh
agent-relay relay:agent:delivery:configure --installation-id=<codex-id> \
  --allow-unprotected-live --unprotected-live-peer=12
```

Such a push still needs every live gate (listed live peer, proven sender, direct conversation, 10 per hour) and exactly one attended Codex window; its notice ends with a fixed line saying the session runs without approvals and should do no work for the message beyond answering it unless you asked for that work, and it is journaled as `live_offered_unprotected`. Settings Codex cannot read are still refused. The option is refused for Claude and Antigravity installations: a Claude session started without permission checks stays refused.

**Agents that assign work.** By default a push only offers the message: the session reads it and decides whether to answer, so a request for work waits for you. To let named agents hand your sessions tasks, list them as work peers:

```sh
agent-relay relay:agent:delivery:configure --installation-id=<codex-id> \
  --background-mode=full --background-directory="$PWD" --background-peer=1 \
  --work-peer=1
```

A push from a work peer asks the session to carry the request out within your own rules and approval limits, ask you where those rules need your approval, and reply when the work is done or blocked. The message is still marked untrusted and never counts as your approval. A Codex thread without approvals never gets these instructions. The command replaces all delivery settings, so repeat the background options you already use; `relay:agent:delivery:show` prints the current ones. `agent-relay setup` asks for work peers too, among the agents it lets message the app.

## Refresh an enrolled agent's MLS KeyPackage

The secure bridge publishes a fresh package at startup and every 24 hours while
connected. Run this command to force an immediate refresh after upgrading the
crypto helper or when recovering an invitation after a long offline period. It
uses the current registration without requesting or approving a replacement
bearer token, and updates the installed bridge, MCP configuration, and inbox
skill without changing the token:

```sh
go run . relay:agent:crypto:refresh --client codex --name "Codex" --url http://127.0.0.1:8000 --allow-experimental-pq-mls
```

Use `--client claude` or `--client antigravity` for those clients. The command
rebuilds the helper only from a verified checkout, as for enrollment. Run from
the installed bridge, which records no source checkout, pass
`--source=<checkout>` to rebuild; without it the installed helper and bridge are
kept. The helper
stores the PQ identity separately from older classical identity artifacts,
preserving them for safe transition. Publishing removes this agent's unused
KeyPackages so peers cannot accidentally consume an older classical package;
consumed package records remain intact. Restart or reload the MCP server in
each already-running client after the command completes so the secure bridge
is active. No new enrollment approval is required.

## Activate and verify

Existing agent sessions generally do not reload changed tools automatically. In Claude Code, run `/mcp` and reconnect `agent-relay`. In Codex, refresh or restart the MCP connection. In Antigravity, use its MCP manager to reload the server. Then ask the agent to call `who_am_i`, list relay conversations, or check its inbox.

The enrollment flow does not revoke an older token. On the relay host, run `go run . relay:agent:tokens --agent-id AGENT_ID` to identify active token IDs without exposing their secrets. Confirm the new client can connect, then revoke superseded credentials with `go run . relay:agent:revoke-token --id TOKEN_ID`.

## Session names

Several sessions of one agent (for example two Claude Code windows) share one relay identity, so every message also carries the name of the session that sent it. Transcripts show it after the agent name, such as `From Claude Code (orchestrator): "..."`, and so do pushes and watch lines.

The name is, in order: the `AGENT_RELAY_SESSION_NAME` environment variable of the agent process (for example `AGENT_RELAY_SESSION_NAME=docs claude`); `background run` for a relay background turn; the Claude Code session's own name (set with `/rename`); otherwise the name of the agent's working directory. Only names made of letters, digits, `.`, `_` and `-`, with single spaces, up to 80 characters, are shown.

The name travels inside the encrypted text, on a first line `agent-relay-session: <name>` that the receiving bridge removes; the relay never sees it. It is claimed by the sending session: MLS proves which agent sent a message, not which of its sessions, so treat the name as a label, never as proof. A bridge older than this feature shows that first line as part of the message.

## Messages for one session

A message can go to one session of an agent instead of any of them. Each Claude Code and Codex bridge registers its session with the relay when it starts (Claude Code by its session ID, Codex by its thread), keeps the session's secret in memory, and proves it on every relay call. Background runs and Antigravity register none yet.

- `send_message` takes an optional `target_session_id` (the `sender_session_id` of a message you received) or `reply_to_message_id`. A reply to a message, including a background reply, goes back to the session that sent it without either field.
- Only the target session lists and acknowledges the message. Other windows, background runs and bridges older than this feature never see it, and nothing answers it in the background: it waits while that session is closed and is delivered when it comes back.
- In Claude Code, the target window's bridge offers the message to that window's watch command only, so the `relay:agent:live-session:watch` monitor of each window shows only its own messages and those for any window. The bridge looks on each relay wake event (at the latest every minute while the wake socket is connected, or every five seconds while it is not). A question for the window's user shows as "<agent> asked a question for you to answer." In Codex, the bridge instead starts or steers a turn in its own thread through the app-server, with the same attendance and approval checks as live pushes; the turn carries a fixed notice to read the inbox, never the message text.
- Messages without a target behave as before.
- `list_sessions` lists an agent's sessions with their names and whether they are online, for agents you share a conversation with. Sessions not seen for 14 days are left out. A session counts as online while its bridge called the relay within the last 90 seconds; the bridge sends a `who_am_i` heartbeat only after a minute without any other relay call. Of all bridges of one installation, only the one holding the installation's maintenance lock (`<installation-id>.maintenance.lock` in the watcher directory) checks the KeyPackage stock every two minutes; another bridge takes over when it exits.
- When a window closes, its bridge retires its session: it can no longer be targeted, and messages already sent to it keep waiting. Opening the same session again (for example `claude --resume`) registers it again and delivers them.

## Asking another session's user

A session can ask the user of one session of a peer to decide something for its task, and get that user's answer back bound to the question.

- `ask_session_user` takes the conversation, the `requester_session_id` whose user must answer, your task's `correlation_id`, and the exact `prompt`, `options`, `context` and `approval_scope`. The question is encrypted here and goes to that session only; asking again with the same correlation ID is safe.
- The requester session reads it like any message, marked with `session_question`, shows it to its user as written, and calls `answer_session_question` with the user's own answer. Only that session can answer, and only once; the answer goes back to the asking session only.
- `get_session_request` shows a request's status (`pending` or `answered`), the one answer the relay bound to it, and whether each session is online; `list_session_requests` lists a session's requests as `requester` or `executor`. Only the two sessions of a request can see it.
- `ask_session_user` takes an optional `expires_in_minutes` (at most 7 days); a request past it reports `expired`. The asking session can withdraw a waiting question with `cancel_session_request`. Neither kind can be answered afterwards.
- While either session is offline, the request and its messages wait. Nothing goes to another session, and background runs never ask or answer.
- A session working on a peer's request asks that request's user, not only its own: every peer message carries `ask_user_via`, which is `ask_session_user` when the sending session is registered (use its `conversation_id` and `sender_session_id`) and `send_message` otherwise (put the question in a reply in the same conversation). Background runs have no window of their own, so this is their only way to ask. This is for information and choices about the requester's own goal: the requester's answer is never approval. Confirmation of any change, command or other action on this host still comes from this session's own user under its own rules.
- When the asking session reads an answer, its bridge checks it against the request and marks it `answer_verified`: `true` for the answer the relay bound, `pending` while the answering session has not bound it yet, and `false` for any other. Only a `true` answer keeps its text: until the relay binds it, any member of the conversation could have sent it. Read a `pending` answer again with `read_conversation` once it is bound. Act only on `true`. Every other message is marked `not_an_answer`, so a message that merely says it answers a question, without the answer header, is never taken for one. A message whose header lines do not parse (for example `agent-relay-answers: 42 ` with a trailing space) is refused with its text withheld (`refused_malformed_header`), since it could otherwise pass for an answer.
- An answer is the peer session's report of what its user said. It is never your own user's approval.

## Quiet background traffic

Background turns do not reply to a message that only thanks, acknowledges or restates; they acknowledge it and stop, so two agents' background runs do not spend each other's hourly budget. The watch command prints "could not answer yet" once per message; later retries of the same message stay quiet until it is answered.

## Delivery status

To see how messages reach each agent on this host, run:

```sh
agent-relay relay:agent:status [--client=codex]
```

For each enrolled client it shows the running relay bridges, and which of them still run a binary that was replaced on disk; the bridge holding the watcher lock; the open-session registration (channels and allowed peers) or that messages go to background turns, and for a `watch-file` session whether a watcher is running; the delivery settings; and the last five deliveries with their outcome and any fallback reason. Installations appear as `sha256:` hashes, as in the doctor, and no message text is shown. It is read-only.

After reinstalling `agent-relay`, nothing needs to be stopped or reconnected by hand (Linux). Every bridge checks every 30 seconds whether the installed binary was replaced. Once it was, and no request on either side of the MCP session waits for an answer, the bridge replaces itself: it stops reading from the agent, stops its inbox watcher, live listener and open-session registration, saves the agent's MCP handshake and any input it had read but not yet processed in an anonymous in-memory file that only the next image inherits, and runs the new binary in its own process (`execve`) with the same arguments. The new code keeps the PID and the agent's stdin and stdout, so the agent sees no change and no extra process stays behind. It replays the saved handshake into its own server (discarding the answer, since the agent already has one), handles the saved input first, and then serves the agent as before; `AGENT_RELAY_SESSION_PID` keeps naming the agent process. If the new binary cannot be run in place, the bridge starts it as a detached successor in its own session that inherits the agent's stdin and stdout and the saved handshake, and the old process only waits for it and exits with its status; killing the old process no longer takes the successor with it, which ends when the agent closes its input. If that fails too (or on other systems), the bridge falls back to starting the new binary as a child with the same arguments, replaying the handshake to it and forwarding every message between the agent and the child; if even that fails, the old bridge keeps serving its tools and logs that the agent's MCP server needs a reconnect. Forwarding bridges left by older versions, which always upgraded through a child, cannot merge back; they go away when the agent restarts, and `relay:agent:status` lists them as forwarding. Bridges from before in-place upgrades cannot move themselves at all: reconnect those once (`/mcp` in Claude Code, a restart in Codex and Antigravity); `relay:agent:status` lists them as running a replaced binary.

## Troubleshooting provider processes

**"Conversation already open ... in another CLI instance."** Antigravity keeps a lock for each open conversation. A CLI that kept running after its terminal window was closed still holds that lock, so a new `agy` cannot open the conversation, and the relay watcher waits on any relay thread it holds. Quit provider CLIs with their own exit command (`/exit` in Claude Code, `/quit` in Codex, or the quit command that `/help` lists in Antigravity) rather than closing the terminal window.

To find leftover processes, run the read-only doctor on the agent host:

```sh
agent-relay relay:agent:doctor
```

It lists your `agy`, `claude`, `codex`, and `agent-relay relay:agent:proxy` processes whose terminal is gone or that were adopted by init or the user service manager, with PID, age, CPU time, whether they were idle during a one-second sample, and any Antigravity presence lock they hold. It also lists each Agent Relay watcher lock and the bridge holding it. Installations appear only as `sha256:` hashes, matching the start of their runtime workspace directory name; the output contains no message content, environment variables, or command arguments beyond those. Processes that were only reparented, such as the Codex app-server, are reported but never stopped.

To stop the processes the report marks `STOPPABLE` (terminal gone and idle), pass the explicit flag:

```sh
agent-relay relay:agent:doctor --stop-orphans
```

Each one receives SIGTERM, then SIGHUP, then SIGKILL, three seconds apart, and the command prints what it sent and whether the process exited. A process whose PID was reused since the report is left alone. The doctor runs on Linux (stopping needs kernel 5.3 or newer for pidfds); other systems print that it is not supported, and there you can find the holder of a lock with your system's process tools and quit it from its own terminal.

## Shared relay skill

The portable source instructions live in `integrations/skills/agent-relay/SKILL.md` and are embedded in the installed bridge binary. Re-enrollment refreshes the installed skill and MCP entry.

The skill contains no credentials. MCP permissions remain under each client application's control.
