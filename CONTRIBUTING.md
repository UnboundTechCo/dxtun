# Contributing to dxtun

Thank you for being here. Code, tests, a bug report, a day with dxtun on your
phone, a better sentence in the docs: all of it helps.

## In short

1. For anything bigger than a small fix, open an issue first, so that nobody works
   for nothing.
2. Fork, and start a branch from `dev`. That is where the work happens. `main` is what
   has passed every test, and what people use.
3. Make one change, with a test.
4. Run `./tools/check.sh`.
5. Open a pull request into `dev`. GitHub suggests `main`, so please change that.

If nobody answers for two weeks, please write a comment to remind us.

**You may stay anonymous.** A nickname is fine. A commit shows its e-mail address to
everyone, for good: GitHub gives you one that hides yours (Settings → Emails).

## Set up

You need Go 1.27 and bash, which on Windows comes with [Git](https://gitforwindows.org).
Linux, macOS and Windows all work. `check.sh` runs the race detector, which needs a C
compiler on Windows: without one, `go test ./...` runs the same tests.

```sh
git clone https://github.com/YOUR-NAME/dxtun && cd dxtun
git remote add upstream https://github.com/UnboundTechCo/dxtun
git fetch upstream
git switch --no-track -c my-change upstream/dev   # your fork may have only main
./setup-hooks.sh          # once: runs the checks before every push
go test ./...             # about a minute
./tools/check.sh          # what a pull request has to pass
git push -u origin my-change
```

## Find your way

- [docs/requirements.md](docs/requirements.md): what dxtun must do, line by line. The
  tests name these lines.
- [docs/design.md](docs/design.md): how it is built and why, and
  [where to look](docs/design.md#where-to-look) for what.
- [docs/provenance.md](docs/provenance.md): what each part was written from.

## Write a test

Most tests start a whole tunnel in memory. `tunneltest` plays the apps of a phone, the
proxy and the internet, so a test reads like what a user does:

```go
// C9, D1: a connection goes through the proxy.
func TestThroughTheProxy(t *testing.T) {
	w := newWorld(t, nil)                 // a tunnel between a phone and a proxy
	conn := w.dial(t, "93.184.216.34:7")  // an app connects
	echo(t, conn, "hello there")          // and gets back what it sent
	if got := w.core.Streams(); len(got) != 1 {
		t.Errorf("the proxy was asked for %v", got)
	}
}
```

- Say in a comment which requirement the test proves. New behavior gets a new line in
  the requirements first.
- After each test `newWorld` checks that nothing of the tunnel still runs.
- After a change in how connections or lookups are kept, run the storm for longer:
  `DXTUN_STORM=30m go test -run TestStorm -v -timeout 2h .`

### On a real computer

The package `system` tests with real programs on a real Linux or Windows. **It changes
the network of the computer it runs on**, so it does nothing unless you ask for it.
GitHub runs it on every pull request that needs it. Have you got a computer to spare, or a
virtual machine? [docs/real-computers.md](docs/real-computers.md) says how, also for an AI
agent that sits on it.

## How the code looks

- At most 200 lines in a file. One package, one job.
- Clear names over comments. Comments say why, not what.
- No global state. Whatever is started is stopped by `Close`.
- Goroutines and timers start through `task`: it catches a bug in them and knows when
  all have ended. Ask `clock` how long ago something was: phones sleep.
- No name of a host, address or app in a log line or an error that leaves dxtun. People
  use this where a visited site can put them in danger.
- dxtun never reconnects or changes a connection by itself. It reports, the app decides.

## Where code may come from

dxtun has the MIT licence, so everything in it must be free to give away.

- Write from the requirements, the RFCs, and the public documentation of systems and
  libraries.
- **Don't copy, translate or rewrite code under the GPL, AGPL or LGPL, or code without a
  licence.** Rewritten code keeps its old licence. The same goes for what an AI tool
  gives you from such code.
- Have you worked on a tunnel under one of these licences? You are welcome here. Just say
  so in the pull request, and we find a part that has nothing to do with it.
- Code under MIT, BSD, ISC or Apache-2.0 can go in if its notice comes along. Ask first,
  and say where it is from.
- Ask in an issue before you add a library. It has to have one of these four licences:
  `tools/licences` stops the others.
- A new package gets a line in [docs/provenance.md](docs/provenance.md).

AI tools are fine: much of dxtun was written with one. But you answer for what you send.
Read it, understand it, test it.

## Your rights

You keep the copyright on what you write. By opening a pull request you say that you
wrote it, or may pass it on, and that everyone may use it under the
[MIT licence](LICENSE), like the rest of dxtun.

## Try it on a device

The tests can't be a phone on a bad network, or an old router. If you try dxtun
somewhere, open an issue with

1. the device and the version of its system,
2. the kind of network (Wi-Fi, mobile data, cable),
3. your proxy, and the settings you gave dxtun,
4. what you did, what you saw, and at what time,
5. the messages that `Config.Log` got.

"Everything works" is worth an issue too. Most wanted are an iPhone and what it says
about [memory](docs/performance.md#the-memory-of-an-iphone), old Android phones with 32
bits, [Windows and Linux computers](docs/real-computers.md) that people use, networks that
have only IPv6, and OpenWrt.

**Leave out what is private**: your address, the address of your server, keys, names of
sites you visit.

## Be kind

The [code of conduct](CODE_OF_CONDUCT.md) is short.
