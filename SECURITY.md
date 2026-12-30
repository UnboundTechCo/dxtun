# Security

People use dxtun where a leak can put them in danger, so please tell us about
security problems before you tell others.

## Report one

Use [Report a vulnerability](https://github.com/UnboundTechCo/dxtun/security/advisories/new)
on GitHub. Only we can read it. If you can't use GitHub, write through our
[contact page](https://unboundtech.de/defyx/contact) that you have found something, without
the details, and we agree on a way.

Please don't open a public issue for it.

Tell us what happens, on which system, and how to see it. A failing test is best.

## What counts

- Traffic or lookups that leave beside the tunnel, except for the
  [known limits](docs/design.md#known-limits)
- A packet, an answer or a list that ends the tunnel or its program, or lets it take more
  and more memory
- A name, an address or an app of a user in a log line or an error
- A list of a country that is taken although nobody we trust signed it
- On Linux and Windows: anything that lets another program use the rights that dxtun runs
  with, or that is left behind in the network settings

A problem in gVisor or another library is best reported there. Tell us too, so that we
update it.

## What we do

We confirm that we got it, find the cause, and tell you when a fix will come. Then we
publish the fix with an advisory, and thank you in it if you like.

Only the newest version gets fixes: `dev` until there are releases, the latest release
after that.
