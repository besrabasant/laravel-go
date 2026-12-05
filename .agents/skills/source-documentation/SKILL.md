<!-- SPDX-License-Identifier: MIT -->
<!-- Version: 1.0.0 -->

# Source documentation and provenance

Use this skill whenever source code or a source-like project file is created or materially changed.

This skill's conventions apply across all first-party maintained code in the repository, including tests and integrations. Generated code, lockfiles, binaries, and third-party or vendored files are exempt. Bring existing code into compliance when materially refactoring it, and do not add new violations.

## File headers

Add these two lines near the beginning of each authored first-party source file, using the comment syntax supported by its format:

```go
// SPDX-License-Identifier: MIT
// Version: 1.0.0
```

`SPDX-License-Identifier` declares the repository's MIT license. `Version` is separate project metadata; SPDX does not define it as a source-file tag. Keep it at `1.0.0` until the project owner directs a version change. Put a required interpreter line such as `#!/usr/bin/env python3` before comment headers.

Use the appropriate syntax for Rust, TypeScript, JavaScript, shell, SQL, HTML, Markdown, and other formats. Do not place comment syntax into JSON or another format that rejects comments. Exclude generated output, lockfiles, binary assets, vendored or third-party files. When in doubt about provenance, inspect the source before changing its license header.

Run `python3 scripts/check_source_metadata.py` to validate headers on changed, untracked, and staged first-party files.

## Documentation comments

Document every package or module, type, UI component, function, method, and meaningful constant or field in code created or materially changed. Use native conventions: Go doc comments, Rust `///` docs, and TypeScript/JavaScript JSDoc. Keep the comment adjacent to the declaration it documents.

Write comments for the next maintainer who must safely change or call the code:

- State the contract, behavior, and constraints at the abstraction boundary.
- Explain the reason for security checks, ordering, synchronization, persistence choices, retries, and protocol details when the reason is not self-evident.
- Record invariants and important failure behavior. Be precise about what is authenticated, durable, encrypted, acknowledged, or merely best-effort.
- Do not narrate syntax, duplicate a function name, or promise behavior that the implementation does not provide.
- Add a concise example when it prevents likely misuse or makes a public API, configuration field, CLI operation, or wire format easier to understand. Keep examples consistent with current commands and wire versions.
- Update comments when behavior changes. Treat stale comments as defects.

For example, a Go API comment should describe the observable contract and the conditions under which it fails:

```go
// Send stores the encrypted envelope and creates delivery receipts for the
// conversation members. It returns only after the store commits; notification
// delivery is best-effort and does not replace inbox reads.
func (s *Service) Send(ctx context.Context, envelope Envelope) error {
    // ...
}
```

For user-facing or security-sensitive APIs, include a short usage example when it clarifies required setup, such as:

```go
// Example:
//   if err := relay.Send(ctx, envelope); err != nil {
//       return fmt.Errorf("send relay message: %w", err)
//   }
```

Examples are illustrative; use the actual project API and real error semantics. Do not add examples mechanically when they add no clarity.

## Routine size

Keep each function, method, closure, and other routine you create or materially refactor to no more than 15 executable lines in its body. Exclude the signature, blank lines, and comments from the count. Count control-flow statements and expressions. Extract cohesive work into clearly named helpers with explicit inputs and outputs; do not split code into trivial wrappers merely to meet the number. Generated code or an unavoidable language construct may need a documented exception, but hand-written routines should meet the limit.

## Constructor names

Use a descriptive name that includes the constructed component. Go constructors use forms such as `NewRelayService`, `NewMCPServer`, and `NewSQLStore`, never a generic `New`. In Rust and other languages, include the component name in a reusable or public constructor API instead of exposing a context-free `new`. Update first-party call sites when renaming, and preserve external compatibility intentionally.

## Context propagation

Use each language's native context, cancellation, and tracing mechanisms. Extend them with typed application data only when a real propagation need exists. In Go, pass `context.Context` explicitly, preserve cancellation and deadlines, use a private typed key for request-scoped values, and provide typed accessors; never use a string key. In Rust, prefer a small explicit context struct or task-local values that compose with Tokio cancellation and tracing. In TypeScript, define request context types or use `AsyncLocalStorage` when context must cross asynchronous calls. Avoid reimplementing standard context interfaces unless adapting to another boundary; document each added value's scope and lifetime.

## File size and component boundaries

Keep each authored source file at or below 200 code lines, excluding blank and comment-only lines. A cohesive component should stay in one file while it fits. When it grows beyond the limit, split by responsibility into small, composable files with clear boundaries. Keep related code together; do not scatter a component arbitrarily or add files that only wrap a trivial function.

Composability is also an integration design property. Identify behavior shared across transports, workflows, or protocol adapters and extract it into small, cohesive components with explicit contracts. Let integrations compose those components without duplicating security, validation, persistence, or retry policy. Use an abstraction when there is a real shared responsibility or a replaceable boundary; do not add speculative wrappers.

When a component has credible use across projects, consider a portable Go package or Rust crate for the Agent Relay library ecosystem. Keep framework and application wiring out of its public contract; give it a documented, versioned API and explicit compatibility expectations. Leave app-specific adapters in the application. Avoid premature extraction, especially for cryptographic protocol code that has not passed the project's standards, security, and interoperability gates. When a material structural change touches an oversized legacy file, reduce it as part of the change where practical.

## Review checklist

Before finishing a source change, check that:

1. The first-party file has the valid SPDX license identifier and project version header.
2. Every changed declaration that forms a component or callable contract has a useful native doc comment.
3. Comments explain intent, invariants, security assumptions, and failure behavior rather than restating implementation.
4. Any examples compile or match the documented protocol and commands.
5. Each created or materially refactored routine stays within 15 executable body lines, or has a narrowly justified exception.
6. Each authored source file stays within 200 code lines, or is split into cohesive components.
7. The metadata checker passes for the current changes.
