I want to create an interactive or cli based mocking tool for go codebase for llm and qa and Devs in experimental mood.

Idea is my tool mockrex takes care of all the mocking, you just give value.

So you start mockrex repl
It asks for target
You say payment.ChargeCard
Mockrex reads the package and function

It creates a git worktree in temp location, creates a main package which calls your target func, but your target func has been rewritten by tool to call new external package methods , and external package methods are in internal directory that return the desired value you ask, ofcourse import paths will be changed accordingly, and package isolation is default and mockrex will find whole graph of external methods from internal package methods called from target method, or function isolation is possible as well

Wdyt

Good idea with a real gap: gomock/mockery need interfaces, and monkey-patching is fragile. Rewriting a copy of the code in a throwaway worktree is the more honest approach, and "you just give values" is a strong pitch.

Hard parts to plan for

Unconstructible return types. If the callee returns *sql.DB, *http.Response or something with unexported fields, "just give a value" breaks. You'll need zero-value, partial-literal, or "bring your own constructor" options.
Value input. Type-aware parsing of user input (JSON/YAML into the exact Go type, including errors, pointers, interfaces, funcs, channels) is a big chunk of the work.
Per-callsite vs per-function mocks. Users will quickly want "first call errors, second succeeds", so mocks need sequences and scenarios, not one fixed return.
Methods and receivers. Rewriting s.repo.Save(x) means handling struct fields, interfaces, embedding, and generics. Start with plain functions and add methods later.
Package-level state. init(), globals, and build tags in the copied package can run real side effects, so strip or flag them.
Where the boundary stops. Stdlib (time.Now, os, net/http) should be an explicit choice: mock by default, or pass through.

Implementation notes

Use go/packages + go/types for resolution and x/tools/go/callgraph for the transitive graph. Don't rely on plain AST.
Go's -overlay build flag can swap files without copying everything, which could be a lighter alternative or complement to worktrees. Worktrees are still the safer default for experiments.
Keep the original function bodies recoverable so you can diff "mocked vs original" and let users unmock one dependency at a time (partial isolation).

For LLMs and QA specifically

Give it a non-REPL mode (a command with JSON in and JSON out, or an MCP server). LLMs are far better at calling tools than driving a REPL.
Save scenarios as files (name, target, mocked values) so QA can replay them in CI.
A record mode that captures real return values once and replays them later would be a killer feature.

Suggested MVP: one package, plain functions only, one fixed value per external call, JSON output of the run. Add methods, sequences, and record/replay after that.

Want me to sketch the architecture or a milestone plan next?

I just want to know two things

Is this a tool worth making

Is this feasible, because I am taking a less explored path of changing the source instead of mocking

Worth making? Yes, with one caveat. The pain is real: testing or poking at a function deep in a call graph means hand-writing interfaces and mocks just to see what it does. Nothing in Go does "point at a function, give values, run it." The caveat is that your strongest audience is LLM agents and exploratory work, not teams with mature test suites. Those teams already have mocking habits and won't switch. Aim at "I want to see how this behaves in situation X, now," and the tool earns its place.

Feasible? Yes, and source rewriting is a sound path, not a risky one. Go's tooling (go/packages, go/types, go/ast, -overlay) is excellent for exactly this, and tools like gotestsum-style generators, go-mutesting, and various instrumenters already rewrite source this way. Because it's a throwaway worktree, a wrong rewrite costs nothing.

The risk isn't the approach, it's the long tail:

Simple functions with primitive or struct returns will work quickly.
Methods, interfaces, generics, and opaque types (*sql.DB, *http.Response) are where most of your time will go.
You'll never hit 100% coverage of real-world code, so the tool needs to fail clearly ("can't mock X because Y") rather than silently produce something wrong.

A realistic expectation is that a useful MVP is a few weeks of work, and "works on most code" takes months of edge cases. If you scope the MVP to plain functions in one package, you'll know within a week or two whether the idea feels good in practice.

Could you give me a ranked list of edge cases going from easy to difficult with a column of possible solutions and workarounds, this way I know what I am aspiring for

# Edge case Solution / workaround

1 Plain function, primitive or struct return Decode the user's JSON into the exact return type and emit a literal
2 Multiple returns including error Accept value + error message, build with errors.New or a named error type
3 Unexported helpers in the same package Copy the whole package into the worktree so unexported symbols still resolve
4 Pointers, slices, maps, nested structs Generate typed decoders from go/types so input validates against the real type
5 Same callee at several call sites Default to per-function mocks, offer per-callsite as an option
6 Call sequences ("fail once, then succeed") Mock holds a scenario list indexed by call count
7 Globals, init(), package-level vars Detect and warn, strip init() by default, allow opt-in keep
8 Stdlib boundary (time.Now, os, rand, net/http) Pass-through allowlist plus opt-in shims; make the boundary explicit per run
9 Import paths, internal/, vendor, replace, build tags Rewrite go.mod and imports in the worktree, honor tags, validate with go build before the run
10 Function-typed params and returns (callbacks) Mock value is itself a canned func that returns the given values
11 Methods on structs (s.repo.Save) Rewrite calls to a generated method table keyed by type and method; start with pointer receivers
12 Interfaces and dynamic dispatch Callgraph is imprecise (use VTA/RTA); mock at the interface method and generate a fake implementing type
13 Opaque types (*sql.DB, *http.Response, unexported fields) Zero value, a registry of known factories (httptest.NewRecorder), or mock one level up at the consumer
14 Channels, goroutines, context Preloaded buffered channels, ctx passed through, hard timeout to catch leaks
15 Stateful dependencies (write then read must agree) Scenario sequences first, tiny in-memory fakes later, record/replay as the real answer
16 Generics Instantiate per observed type args, or refuse in v1 with a clear message
17 Embedding and method promotion, type switches Resolve via go/types method sets; warn when the static answer is ambiguous
18 Reflection, unsafe, struct-tag driven behavior, generated code Detect and warn that mocks may behave differently; don't try to fix
19 Cgo, assembly, go:linkname Unsupported; fail clearly and name the offending symbol
20 Huge call graphs (hundreds of boundaries) Depth limit, group by package, interactive "mock all / pick / skip" prompts

How to read it: 1-10 is your MVP and covers most plain business logic. 11-15 is the "feels real" phase where most of your time goes. 16-20 should mostly be detect-and-refuse, since a clear "can't mock X because Y" is worth more than a silent wrong answer.

Can you explain case 8 and 13 with example? Also if I reach till 15 would it still be a worthy tool

Case 8: stdlib boundary

Say payment.ChargeCard calls time.Now() for a receipt timestamp, rand for an idempotency key, and http.Post to a payment gateway. Mockrex must decide what to do with each:

http.Post: pass-through means a real network call (maybe a real charge), so it must be mocked.
time.Now and rand: pass-through works, but the output differs every run. For an experimentation tool you usually want these pinned (fixed time, fixed seed).

So the boundary can't be implicit. A sensible default is to mock anything with side effects (network, disk, exec), pin clock and randomness, and show the user the list so they can flip any item.

Case 13: opaque types

Say ChargeCard calls db.QueryRow(...), which returns a *sql.Row. The user can't "give a value" for that, because its fields are unexported and there's no literal to write. Same problem with *http.Response: the struct is fillable, but its Body is an io.ReadCloser, so you'd need a factory like io.NopCloser(strings.NewReader(...)).

The best workaround is to mock one level up. Instead of mocking QueryRow, find the nearest boundary whose return type is constructible, like a loadCustomer(id) helper returning a Customer, and ask for that value instead. Fall back to a registry of known factories for common stdlib types, and zero value as a last resort. The rule: mock at the highest point where "just give a value" still works.

Is it worthwhile if you reach 15?

Yes. Cases 1-15 cover most real application code: business logic, DB and HTTP calls, interfaces, sequences. Cases 16-20 are rare enough that refusing clearly is fine.

Case 13 is the make-or-break one, since nearly every real function touches a DB or HTTP client. If you handle it well, the tool is useful even if 14-15 are rough. Case 15 (stateful fakes) can be deferred, because record/replay covers most of that need later.

How can case 8 and 13 be solved

Case 8: stdlib boundary

Treat it as a classification problem with a built-in table, not a per-run decision:

Pure (strings, strconv, sort, encoding/json, math): pass through untouched.
Nondeterministic (time.Now, math/rand, crypto/rand, uuid libs): rewrite the call to a Mockrex shim package that returns pinned values (fixed clock, seeded random). The user can override the value.
Side-effecting (net/http, net, os file ops, os/exec, database/sql): treated as mock boundaries, same as any external function.
Unknown stdlib function: default to mocked, since that's the safe failure.

Before running, show the plan as a table (function, class, action) so the user can flip any row. Save overrides in a config file so they stick between runs.

Case 13: opaque types

Use a ladder and take the first rung that works:

Mock up. Walk up the call chain to the nearest function whose return type is constructible (all exported fields, or basic types) and mock that instead. Use go/types to test constructibility.
Mock down. For well-known types, keep the real object but fake the layer beneath it. A real *sql.DB backed by a tiny fake database/sql/driver that returns your canned rows, and a real *http.Client with a custom RoundTripper returning your canned response. This is the same trick go-sqlmock uses, and it's more reliable than faking the type itself.
Factory registry. A built-in list of how to build common types (*http.Response with a NopCloser body, *httptest.ResponseRecorder, *bytes.Buffer).
User-supplied constructor. Let the user point to a small Go file that builds the value.
Zero value with a warning, as a last resort.

The rule of thumb: mock up when the code has a clean seam, mock down for DB and HTTP, and only fake the type directly when nothing else works. Rungs 1 and 2 handle most real code.

Can you give a list of most common mock up and down cases

Mock up (replace a helper higher in the call chain)

Situation What you mock Why it works
Handler calls repo.GetUser(id) which wraps db.QueryRow().Scan() GetUser, returning a User Return type is a plain struct
Code calls a thin wrapper around an SDK client (Stripe, S3, SES) The wrapper function SDK types are huge and opaque, your wrapper's types usually aren't
loadConfig() wraps os.ReadFile + json.Unmarshal loadConfig, returning a Config Skips the filesystem entirely
fetchRate(currency) wraps an HTTP call and JSON decode fetchRate, returning a float64 You care about the rate, not the response plumbing
sendEmail(to, body) wraps SMTP or an API client sendEmail, returning error Only success or failure matters to the caller
cache.Get(key) wraps Redis cache.Get, returning value, found Redis client types are opaque
auth.CurrentUser(ctx) wraps token parsing and lookup CurrentUser, returning a User Skips JWT and session machinery
queue.Publish(msg) wraps Kafka, NATS, or SQS Publish, returning error Fire-and-forget, only the error matters

Mock down (keep the real type, fake the layer beneath)

Situation What you fake Why it works
Code takes *sql.DB directly and runs queries A fake database/sql/driver returning canned rows Real *sql.DB, scripted results
Code takes *http.Client or uses http.DefaultClient A custom http.RoundTripper Real client, canned *http.Response
Code calls http.Get / http.Post on the default client Swap http.DefaultTransport in the shim One swap covers every call
Code reads from an io.Reader or fs.FS strings.NewReader or fstest.MapFS Stdlib already provides in-memory fakes
Code uses os/exec to run a command A shim returning canned stdout, stderr, and exit code exec.Cmd is opaque, so fake the runner
Code takes net.Conn or a listener net.Pipe() with a scripted peer In-memory real connection
Code uses time.Sleep, tickers, or timers A fake clock the shim advances instantly Real behavior, no waiting
Code writes to a file A temp dir or in-memory FS Real writes, no side effects

Rule of thumb: if the boundary function returns a type you can write as a JSON literal, mock up. If the code is handed an opaque client object directly (*sql.DB, *http.Client), mock down. Mock up is also the better default for the REPL, because it asks the user for one meaningful value ("what should GetUser return?") instead of asking them to script SQL rows.

Can you please give me a thorough architecture diagram

Here is the overall layered architecture, followed by what lives inside the temp worktree.

Next is the generated worktree for payment.ChargeCard, showing which parts stay original and which are swapped.

The two diagrams cover the layers and the generated worktree. The layers run top to bottom, and the worktree is what the generation layer produces.

Interfaces: the REPL, CLI and MCP server are thin shells over one session controller. Build the CLI JSON mode first, since the REPL and MCP can both call it.
Analysis: it only reads code and produces a plan (what to mock, up or down, and which values are needed). Keeping it separate from generation lets you show the plan to the user before anything is written.
Generation: this is where the worktree, rewriting and stubs get built. It never touches your real repo.
Execution: the runner and collector handle build, run, timeout and output. Results are JSON so LLMs and CI can consume them.
Persistence: scenarios, config and fixtures are plain files, so a QA run can be replayed later.

In the worktree, the shim package pins the clock and randomness, and the mock package is the single place your values enter. The rest of your code is copied untouched, so any behavior change comes from your values.

Tapping a box in either diagram will ask me to go deeper on that component. I'd start with the Classifier and Planner, since they decide whether the tool feels magical or frustrating.

One last question, how to mock an arbitrary third party library

Treat third-party libraries like the stdlib boundary: classify first, then pick the highest rung that works.

1. Classify each library

Pure (lodash-style helpers, uuid parsing, decimal, slug): pass through, copied via the module cache.
Nondeterministic (uuid generation, gofakeit): route to a shim, same as rand.
Side-effecting (SDKs, DB drivers, HTTP clients, Redis, Kafka): mock boundary.
Unknown: default to mocked, and show the plan so the user can flip it.

Detect side effects by looking at what the library imports (net, net/http, os, database/sql) and walking its call graph, so you don't need a hand-maintained list for most libraries.

2. Choose the mock level

Mock up (default). Walk up to the nearest function in the user's own code whose signature is constructible, and mock that. This sidesteps the library entirely and works for any library, including ones you've never seen.
Mock at the library's public boundary. If the user calls stripe.Charge.New(...) directly, mock that function and return a value of its response type. This works when the response is a plain struct, which is true for most SDKs.
Mock down for known transports. Most SDKs ultimately use http.Client, so swap the RoundTripper and return canned responses. This keeps the real SDK parsing and covers hundreds of libraries with one mechanism. The same applies to DB drivers via a fake driver.
Built-in recipes for the top 10-20 libraries (AWS SDK, Stripe, gRPC, Redis, GORM, Mongo). Ship these as a community-contributed registry, since the long tail is too big for you alone.
Refuse clearly when none work (cgo, unexported-only types, reflection-heavy libraries).

3. Practical rules

Never rewrite third-party source. Leave it in the module cache and only rewrite call sites in the user's code. This avoids vendor, version and license headaches.
Mock at the call site, not inside the library. Your rewriter changes client.Do(req) into a mock call, so the library never runs.
Pin versions. Record the library version in the scenario file, so replays still match when the API changes.
Interfaces help. If the library exposes an interface (s3iface, driver.Conn), generate a fake type implementing it, which is far cleaner than patching call sites.

Honest expectation: rung 1 plus the RoundTripper trick in rung 3 will cover most real code. Per-library recipes are an ongoing community effort, not something you finish.

How does Mockrex rewrite the target function body?

The rewriter works on the type-checked syntax tree, not on text, and only changes call sites. Everything else in the function stays as written.

The steps

Load with types. go/packages gives the AST plus types.Info, so every call expression resolves to the exact function or method it targets.
Pick what to rewrite. The classifier's plan decides which callees are boundaries. In package isolation (the default), only calls that leave the package are rewritten and intra-package calls run real. In function isolation, only the target's body is kept real and every callee, including same-package helpers, becomes a boundary.
Swap the callee, keep the call. Each boundary call is replaced by a call to a generated function with the identical signature. Arguments are still evaluated in the same order, so the mock can record them for the trace.
Tag every call site. Each rewritten call gets a stable ID (function plus position), which is how scenarios say "second call to Save returns an error."
Fix imports. The original imports of mocked libraries are removed if now unused, mock and shim packages are added, and module paths are repointed to the worktree.
Preserve positions. Line directives map the rewritten file back to the original, so panics and logs still point at the user's real lines.
Validate. Format, then go build and go vet in the worktree. If it fails, report which rewrite broke and why, rather than running something half-correct.

Shapes that need special handling

Methods: the receiver becomes an explicit first argument of the mock.
Multi-value returns and error: the mock returns the same tuple.
defer and go calls: the callee is swapped but the statement form is kept.
Function values (passed around, not called): the reference is replaced with the mock function itself.
Closures and generics: closures are rewritten in place, and generics are refused in v1.

Worked example: ChargeCard calls a loadCustomer helper, time.Now, and gateway.Post. After rewriting, the loadCustomer call goes to a mock returning your Customer value, time.Now goes to the pinned-clock shim, and gateway.Post goes to a mock returning your response or error. The validation logic and arithmetic between those calls is untouched.

Use a decorated-syntax library like dst rather than plain go/ast, because it keeps comments and formatting stable, which makes the "original vs rewritten" diff readable.
