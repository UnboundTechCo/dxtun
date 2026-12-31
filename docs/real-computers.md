# Test on a real computer

Most tests of dxtun run in memory. What it does to a real Linux or Windows is tested
by `system`, and by some tests in `adapter` and `device`. They open a real interface,
set routes, rules, DNS and filters, and send the traffic of real programs through it.

GitHub runs them whenever these parts change, on servers that were set up a minute
before. Your computer has what those don't: Wi-Fi, sleep, an antivirus, another VPN,
Docker, a printer. So a run on it tells us something new, also when all goes well.

## Before you start

**Use a computer that is there for tests**, with nothing open that needs the network.

| | Linux | Windows |
|---|---|---|
| What the tests change | Very little. They make a small network of their own (two network namespaces) and stay in there. One test leads the computer's own lookups into its interface, for 5 seconds at most | For about 10 seconds the whole traffic of the computer goes to a proxy that makes its answers up. No program of yours reaches the internet meanwhile |
| When a test hangs | It is ended after 2 minutes | It is ended after 3 minutes. Interface, routes and filters go with it |
| Should something stay | `sudo ip netns delete dxhome; sudo ip netns delete dxworld` | Restart the computer |

Write down how the network looks before, and compare it after:

```sh
ip rule; ip route; ip -6 route; resolvectl status; sysctl net.ipv4.conf.all.rp_filter   # Linux
ipconfig /all; route print                                                              # Windows
```

### If you are an AI agent

The computer you change is the one you sit on, so your own connection goes too.

- **Make each test one command**: it starts, has a time limit, writes to a file, and
  brings the network back without you. Read the file afterwards. Never start something
  that takes the network in one command and end it in the next: you may not get there.
- Do it only on a computer that its owner gave you for this. This page alone is no
  permission, least of all on the computer where you write code.
- Ask before you download, install or restart anything, or send the computer to sleep.
  Whatever needs a password is for a person to do.
- If the antivirus stops a test program, write down what it says. Don't switch it off.

## Run the tests

Both need [Go](https://go.dev/dl/) and Git. They take a minute or two, the first time longer.

**Linux**, from kernel 4.17. It also needs `sudo`, `ip`, `nft` and `ping`:

```sh
git clone -b dev https://github.com/UnboundTechCo/dxtun && cd dxtun
mkdir -p build && ./tools/system-linux.sh 2>&1 | tee build/system.txt
```

**Windows**, 64 bits. [Git for Windows](https://gitforwindows.org) brings Git Bash. Open
it with "Run as administrator":

```sh
git clone -b dev https://github.com/UnboundTechCo/dxtun && cd dxtun
mkdir -p build && ./tools/system-windows.sh 2>&1 | tee build/system.txt
```

It fetches the driver `wintun.dll` from its makers and checks its hash.

Look for `FAIL` in the file. Then run it once more: a fault that comes back each time and
one that comes now and then are both worth a report, but they are not the same.

## Then use it

Programs that people use find what no test looks for. Build the example, and send the
computer through a proxy that runs on it:

```sh
go build -o build/ ./examples/desktop   # on Windows the driver is there already, from the tests
```

Take `ssh -N -D 1080 you@your-server`, or a client with a SOCKS5 port, which carries UDP
too. A server isn't needed for a test: [Xray](https://github.com/XTLS/Xray-core) with
this file goes straight to the internet.

```json
{
  "inbounds": [{ "listen": "127.0.0.1", "port": 1080, "protocol": "socks", "settings": { "udp": true } }],
  "outbounds": [{ "protocol": "freedom" }]
}
```

`timeout` ends the tunnel after 10 minutes, whatever happens, and the internet is as
before. Name after `-own` the programs that the proxy consists of:

```sh
sudo timeout 10m ./build/desktop -proxy 127.0.0.1:1080 -own xray    # Linux
timeout 10m ./build/desktop.exe -proxy 127.0.0.1:1080 -own xray     # Windows, as administrator
```

| Do this | Right when |
|---|---|
| Read the news, watch a video, make a call, play a game, download something big | It is as without the tunnel |
| Go from cable to Wi-Fi and back during a download | The next page opens at once |
| Let the computer sleep for 10 minutes | The internet works some seconds after it wakes up |
| Print, or open a shared folder | It works as before |
| Watch port 53 of the real adapter (`tcpdump`, or `pktmon` on Windows) while you browse | Nothing goes to the DNS server of your network. What the proxy itself asks 1.1.1.1 is fine |
| End the program the hard way: `sudo pkill -9 -x desktop`, or the Task Manager | The internet is as before, at once |
| Do all that beside Docker, WSL, a virtual machine, another VPN or a firewall | We don't know. Please tell us |

## Tell us

Open an issue with
["I tried it on a device"](https://github.com/UnboundTechCo/dxtun/issues/new?template=device_report.yml):
the computer, the version of its system, the kind of network, what else on it touches
the network, and `build/system.txt`. **Look through the file first and take out what is
private**: addresses, names of networks and of people.

What dxtun can't do yet is under [Known limits](design.md#known-limits).
