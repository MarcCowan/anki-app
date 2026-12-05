# Incident follow-ups: heartbeat alerting and safe kernel reboots

Status: **draft**, awaiting review.

**Goal:** close the open action items from `docs/incidents/2026-11-17-vm-kernel-ext4-crash.md`, so that a bad
update or a silent failure is detected within about 20 minutes, and a bad kernel goes back to the last good one by
itself. Covers items 1, 3, 4, 8 and 9 (code and docs) and lists items 5, 6 and 10 (hands-on cleanup in Cloud Shell).

**Why now:** item 2 turned automatic kernel reboots back on. Until this plan is done, the VM is in the same state as
before the outage: it boots new kernels unattended, can't go back by itself, and nothing alerts.

**Where it runs:** everything below lives under `deploy/vm/` and reaches the VM only when `setup.sh` is copied over and
run again (runbook section 6, "Re-run host setup"). Image deploys never change these files.

## 1. Heartbeat (items 1 and 8)

A dead-man's switch: the VM pings an outside service every 5 minutes, and the service alerts when the pings stop.
A hung VM can't send an alert, so detection has to come from silence. Service: healthchecks.io (free tier, email
alerts). Chosen over an outside uptime check on the public `/mcp` route because an inbound check can't see the VM's
outbound faults (DNS, backups, deploys), and over Cloud Monitoring because that has no simple heartbeat.

- **New script `deploy/vm/anki-heartbeat`**, run by `anki-heartbeat.timer` every 5 minutes. It runs the checks
  below. If all pass, it pings the success URL; otherwise it pings `<url>/fail`. Either way the body (plain text,
  under 1 KB) lists each check and its result.
- **Ping URL** lives in `/etc/anki-app/heartbeat.env` (root, 0600, `PING_URL=...`), never in the repo. If the file
  is missing, the script logs that and exits 1 (a failed unit). The URL works as a password: anyone holding it can
  send false "all clear" pings.
- **The body never contains** card content, tokens, host names, IP addresses or the tailnet name. It may contain the
  image's short sha, the kernel version and check names.
- **Checks:**

  | Check | Fails when | Would have caught (11-17) |
  |---|---|---|
  | App healthy | `GET /api/health` on `127.0.0.1:8080` (Host `localhost`) isn't 200, or its version isn't the sha in `image.env` | The outage, from the first missed ping |
  | Deploy up to date | The `:main` digest the updater last saw differs from the deployed one for 15 minutes or more. While `/etc/anki-app/paused` exists, it passes and says "paused" | Deploys blocked by DNS |
  | No failed units | `systemctl --failed` lists any unit (names go in the body) | `anki-offsite` failing |
  | Off-site copy recent | The newest off-site success is more than 26 hours old | Backups failing for 4.5 days |
  | DNS | `getent hosts storage.googleapis.com` fails, or `/etc/resolv.conf` isn't a symlink to the systemd-resolved stub | The DNS fault itself |
  | Kernel | A newer installed kernel was tried and fell back (section 2) | A bad kernel next time |

- **Changes to existing scripts** (so the checks have something to read):
  - `anki-offsite` writes a timestamp to `/var/lib/anki-app/deploy/offsite-ok` after each successful copy.
  - `anki-update` records the `:main` digest it sees, and when it first saw it, in
    `/var/lib/anki-app/deploy/latest-seen`. The heartbeat then needs no registry access.
- **Service settings (hands-on):** period 5 minutes, grace 15 minutes. So a hang alerts within about 20 minutes,
  and the 04:30 reboot (a few minutes) doesn't alert.

## 2. Safe kernel reboots (item 3)

Only one kernel runs at a time, but several are installed in `/boot`, and GRUB picks one at each boot. GRUB keeps a
**default** entry and an optional **next boot only** entry, which is used up at that boot.

- **`setup.sh`** sets `GRUB_DEFAULT=saved` and runs `update-grub`. If no saved default exists yet, it saves the
  running kernel as the default.
- **Kernel hook** `/etc/kernel/postinst.d/zz-anki-trial-boot`, installed by `setup.sh`. It runs after Debian's own
  `zz-update-grub` and, when a kernel newer than the default is installed, sets `grub-reboot` to that kernel. The
  default stays on the known-good one. The 04:30 automatic reboot then boots the new kernel, so security fixes run
  from the first night.
- **Restart on a crash:** `/etc/sysctl.d/60-anki-panic.conf` with `kernel.panic_on_oops = 1` and
  `kernel.panic = 10`. In the incident, after the second oops the guest froze rather than rebooting, so no
  fallback could have happened. With these settings an oops panics, and 10 s later the VM restarts. GRUB's
  one-shot is already used up, so it loads the default (old) kernel. Cost: an oops that the system might have
  survived now causes a restart. On a single-purpose VM, a restart is better than limping on.
- **Confirm script `deploy/vm/anki-kernel-confirm`**, run hourly by a timer. If the running kernel isn't the saved
  default, has been up for 24 hours, and `journalctl -k -b` shows no `BUG:`, `Oops` or `panic` lines, it runs
  `grub-set-default` for the running kernel. The 24 hours is because kernel 55 ran for 3h20m before its first crash,
  so a short check would have approved it. Cost: a reboot inside those 24 hours goes back to the old kernel for a
  while.
- **Fallback detection:** the heartbeat's kernel check fails when the running kernel is the default but a newer
  installed kernel has a trial recorded (the hook writes `/var/lib/anki-app/deploy/kernel-trial`, the confirm
  script clears it). The bad kernel isn't retried automatically. The next kernel release starts a new trial.
- **Not changed:** Debian keeps the running, newest and previous kernels when it removes old ones, so the known-good
  kernel stays installed through a trial. Implementation checks this on the VM (`/etc/apt/apt.conf.d/01autoremove-kernels`).

## 3. DNS set-up check (item 9)

`setup.sh` makes sure `/etc/resolv.conf` is a symlink to `/run/systemd/resolve/stub-resolv.conf`. If it isn't,
`setup.sh` fixes it and restarts tailscaled, then checks that `getent hosts storage.googleapis.com` works, and stops
with an error if not. This prevents the fragile set-up that broke on 11-17. The heartbeat's DNS check only spots it
once it has broken.

## 4. Runbook (item 4)

New section in `docs/runbooks/vm.md`: "Heartbeat alert, or VM `RUNNING` but off the tailnet". It covers:

- reading the alert body;
- the serial log check for an oops;
- `reset`;
- what a kernel fallback looks like;
- the rescue-VM procedure, moved from the incident report.

Also:

- add the DNS and `grub-editenv list` checks to the post-reboot checks;
- document `heartbeat.env` in section 2.

## 5. Tests and verification

- Test-first, in `deploy/vm/test/`, using stubs, in the same style as the existing suites:
  - `heartbeat_test.sh`: each check passing and failing, the paused case, the missing env file, and no secrets in
    the body;
  - `kernel_test.sh`: confirm before 24 h, after 24 h, with an oops in the log, and the fallback case.
- New stubs as needed (`grub-editenv`, `grub-set-default`, `journalctl`, `uname`, `getent`).
- `shellcheck` must stay clean.
- Done bar: `bash scripts/check.sh`.

## 6. Hands-on steps (Marc)

1. Create the healthchecks.io check (period 5 min, grace 15 min, email alert), and put its ping URL in
   `/etc/anki-app/heartbeat.env`.
2. After merge: snapshot, then copy `deploy/vm` to the VM and run `setup.sh`. Check `systemctl list-timers 'anki-*'`,
   `grub-editenv list`, `sysctl kernel.panic_on_oops`, and a green check on the dashboard.
3. Alert test: `systemctl stop anki-heartbeat.timer` for 25 minutes. An email should arrive. Start the timer again.
4. Crash-restart test (in daytime): `systemctl stop anki-app`, then `echo c > /proc/sysrq-trigger`. The VM should
   come back by itself within about a minute, on the default kernel.
5. Cleanup in Cloud Shell:
   - item 6, any time: turn off the Compute API in the default Cloud Shell project. Check that the project isn't
     the app's first.
   - item 5, from 11-27: delete the pre-repair snapshot.
   - item 10, from 11-29: delete the pre-kernel-56 snapshot.
6. Update the incident's action-item statuses.

## Risks

- **A bug in the kernel hook or the confirm script** could leave GRUB booting the wrong kernel. Mitigations: tests,
  the snapshot in step 6.2, and `grub-editenv list` in the post-reboot checks.
- **False alerts** (for example, the service itself having a problem) cost an email and a look. The opposite risk, a
  silent outage, is what this plan is for.
- **The heartbeat depends on a third-party service.** If it shuts down, the alerts stop silently. Mitigation: the
  quarterly restore drill (runbook section 8) also checks that the dashboard shows recent pings.
