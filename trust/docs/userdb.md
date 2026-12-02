# OwnGroup and systemd's userdb: a design

Status: a design for review. No code reads userdb yet. Until this design is ruled on and a build lands,
`OwnGroup` answers not ok wherever `nsswitch.conf` names `systemd`, as it does today.

## What changes, and what does not

Today `OwnGroup` answers ok only where `nsswitch.conf` names `files` and no other source for `passwd`,
`group`, `initgroups` and `subid`. Many distributions ship `passwd: files systemd` and
`group: files [SUCCESS=merge] systemd`, so on those hosts it always answers not ok.

The build reads systemd's userdb for `passwd` and `group` alone. On a host whose `passwd` or `group` line
names `systemd`, it reads every record nss-systemd could give, adds them to the records of `/etc`, and
applies the rule `OwnGroup` applies today to the whole set. If any record, from any source, gives the gid
to another account or another member, the answer is not ok. If a source cannot be read in full, the
answer is not ok.

What stays as it is:

- `subid` names `files` alone, or `OwnGroup` answers not ok. No source but `files` is read for subid.
- `initgroups`, where the file names it, names `files` alone. (Question 3 below asks whether it should
  take `systemd` too.)
- Every other source (`sss`, `ldap`, `nis`, `compat`, `altfiles`, `mymachines` and the rest) still answers
  not ok, on any of the four lines.
- The rules on `/etc/passwd`, `/etc/group` and `/etc/subgid` do not change.
- Off Linux nothing changes.

The facts below are from systemd's source at main
`cfd0b31b723b81d8ab5a64d1bebde64680e16201`, compared with the tags v254 to v258. Paths are under `src/`.

## The principle: a union, never a choice

nss-systemd does not merge its sources. It takes the first reply that arrives, drops the rest, and never
reports a conflict (`shared/userdb.c`, `userdb_process`). The record a login gets can therefore differ from
one call to the next.

`OwnGroup` must not model that race. It reads every source, keeps every record, and asks one question:
does any record, wherever it came from, let another account hold the gid? Two records that agree are the
same account. Two records for one uid or one name that disagree answer not ok.

The rule is safe because every condition of "ok" holds less often as records are added. Reading a source
nss-systemd would skip can only turn ok into not ok, never the reverse. So where the design is unsure
whether systemd reads something, it reads it.

## The sources

### 1. The drop-in folders

These are the five folders of `USERDB_DROPIN_DIR_NULSTR` (`shared/userdb-dropin.h:8-14`), in systemd's
order:

1. `/etc/userdb`
2. `/run/userdb`
3. `/run/host/userdb`
4. `/usr/local/lib/userdb`
5. `/usr/lib/userdb`

The ticket names four. systemd reads `/usr/local/lib/userdb` too, so the build reads all five. Reading the
fifth narrows, as it can only add records. Question 1 below asks for a ruling on this.

v254 also adds `/lib/userdb` on split-usr builds. The build reads `/lib/userdb` as well. Where it is a link
to `/usr/lib/userdb`, its records are the same ones, and the union joins them.

In each folder, the build reads every file with one of these suffixes:

- `.user`
- `.group`
- `.user-privileged`
- `.group-privileged`
- `.membership`

The stem of a `.membership` file must be `user:group`.

systemd lets an earlier folder mask a later one. `/dev/null` links mask by name, and a non-ENOENT error in
an earlier folder stops the search (`basic/fileio.c`, `search_and_fopen_nulstr`; `conf-files.c`). The
build ignores masking and reads every file in every folder. A link to `/dev/null` adds no record, and the
file it masks is still read. This is the union rule.

systemd's enumeration lists only files whose stem is a number (`shared/userdb.c:1331-1340`). A
`name.user` file with no `<uid>.user` beside it never appears in `userdbctl user`. A login by that name
still finds it. So the build reads every `*.user` and `*.group` file, whatever its stem. This is the
clearest case where enumerating userdb the way systemd does would miss an account.

The build checks these, and any one that fails answers not ok:

- A folder that is not there adds nothing. Any other error opening or listing a folder answers not ok.
- Each folder, and each file it reads, is owned by root and not writable by its group or by others.
  Links are followed, as systemd follows them, and the target is held to the same rule. A writable drop-in
  is a grant to whoever can write it.
- A record whose name or id disagrees with its file name answers not ok. systemd refuses such a record
  (`shared/userdb-dropin.c:96-100,240-244`).
- A file that cannot be read, a file that is not JSON, or a record that the rules under "Reading a
  record" refuse, answers not ok.
- The folder and file bounds under "Bounds" hold.

### 2. The varlink services

These are every entry in `/run/systemd/userdb`. nss-systemd talks to each socket on its own, and never to
the Multiplexer, because it always excludes NSS (`nss-systemd/userdb-glue.c:16-30`; `shared/userdb.c:690-757`).
The build talks to every socket the directory holds. Each one belongs to a known service with a stated
rule, or it is unknown:

| Service | Made by | Enumerates | The build's calls |
|---|---|---|---|
| `io.systemd.Multiplexer` | systemd-userdbd | yes | point lookups and enumeration |
| `io.systemd.NameServiceSwitch` | userdbd (a link to the Multiplexer) | yes | point lookups and enumeration |
| `io.systemd.DropIn` | userdbd (a link to the Multiplexer) | yes | point lookups and enumeration |
| `io.systemd.DynamicUser` | PID 1 | yes, the users allocated now | point lookups and enumeration |
| `io.systemd.Home` | systemd-homed | yes | point lookups and enumeration |
| `io.systemd.Machine` | systemd-machined | no | point lookups alone |
| `io.systemd.NamespaceResource` | systemd-nsresourced (v256 on) | no | point lookups alone |

nss-systemd skips the three userdbd names. The build queries them anyway, under the union rule. They add
the host NSS view that a process with `SYSTEMD_NSS_SERVER_SIDE_NSS` set would see, and drop-ins served by
the daemon.

**What "unknown service" means.** It is any entry in `/run/systemd/userdb` whose name is not in the table.
That includes homed's `io.systemd.Home.<suffix>` instances, and any entry that is not a socket. The
directory itself is held to the drop-in ownership rule. An unknown service answers not ok. A new service
in a later systemd therefore costs ok until it gets a row here, with its rule read from systemd's source.

**The point lookups.** These are made of every service, in two rounds. The first round finds the account
for the effective uid `U`:

- `GetUserRecord {uid: U}`

The second round uses the account's name `N` and primary gid `G`, as the union of every source gives them:

- `GetUserRecord {userName: N}`
- `GetUserRecord {uid: G}`
- `GetGroupRecord {gid: G}`
- `GetGroupRecord {groupName: N}`
- `GetMemberships {groupName: N}`

`GetUserRecord {uid: G}` finds a user whose gid is absent and so defaults to its uid
(`shared/user-record.c:2106-2112`).

**The enumerations.** These are made of the services that enumerate:

- `GetUserRecord {}`, to find every user whose primary gid is `G`, since no call filters on gid.
- `GetGroupRecord {}`
- `GetMemberships {}`

Each call names its socket's service in `service`, uses `more` for the enumerations, and reads replies up
to the one with no `continues`.

**Machine and NamespaceResource.** Neither enumerates, so neither can list every user whose primary gid
is `G`. Their records are synthesized from uid ranges, and the source fixes their shape:

- machined serves users `vu-<machine>-<uid>` and groups `vg-<machine>-<gid>`, only for host ids of 0x10000
  and above. Every user it serves has gid 65534 (`machine/machined-varlink.c:56,88,256`).
- nsresourced serves users `ns-<name>-<n>`, each with gid 65534, and groups at `start_gid+n`
  (`nsresourced/nsresourcework.c:114,131,245,261`).
- Both answer `NoRecordFound` to every `GetMemberships`.

So a user of either service never has `G` as its primary gid unless `G` is 65534, which is never ok (see
"The synthesized ids"). A group of theirs at `G` is found by `GetGroupRecord {gid: G}`. The build also
checks that every user record these two return has gid 65534. If one does not, the shape has changed, and
the answer is not ok. Question 2 below offers the narrower choice: not ok whenever either
socket is present.

**Errors from a service.** Only `io.systemd.UserDatabase.NoRecordFound` means "no record". Each of the
following answers not ok:

- any other error reply, including:
  - `EnumerationNotSupported` from a service the table marks as enumerating;
  - `ConflictingRecordFound`, which systemd's own client folds into "no record";
  - `NonMatchingRecordFound`;
  - `ServiceNotAvailable`;
  - `BadService`;
  - a method the service does not know;
- a connect that fails, a stale socket included;
- a peer that is not uid 0 by `SO_PEERCRED`;
- a reply that is not JSON or is refused under "Reading a record";
- a reply for a lookup that is not the record asked for;
- the deadline passing (see "Bounds").

### 3. The ids nss-systemd synthesizes

nss-systemd and its client synthesize some records with no file and no service. The build answers not ok
where `G` or `U` is one of these:

- 0 (root);
- 65534 (nobody), whether or not `/etc/systemd/dont-synthesize-nobody` exists;
- the foreign range, 0x7FFE0000 to 0x7FFEFFFF (`shared/userdb.c:1027-1034`, from v258).

None of these is an account's own group.

## Reading a record

These rules apply to drop-ins and to varlink replies alike. Anything outside them answers not ok:

- The JSON is valid UTF-8, holds no duplicate key, and every uid and gid is an integer from 0 to
  4294967294. 65535 is refused, as systemd refuses it.
- **User records.** The build reads:
  - `userName` and `aliases` (v258), every name the user answers to;
  - `uid`;
  - `gid`, which is the uid where it is absent;
  - `memberOf`.
- **Group records.** The build reads:
  - `groupName` and `aliases` (v262);
  - `gid`;
  - `members`;
  - `administrators`, counted as members;
  - the `privileged` section's `hashedPassword`.
- **`binding`.** Only the entry keyed by this host's machine id applies, as systemd applies it. The build
  reads `/etc/machine-id` for that. If a record has a `binding` or `perMachine` section and the id cannot
  be read, the answer is not ok.
- **`perMachine`.**
  - An entry that matches by `matchMachineId` or `matchNotMachineId` is judged against the machine id, as
    systemd judges it.
  - An entry that matches by `matchHostname` or `matchNotHostname` answers not ok if it sets `uid`, `gid`,
    `memberOf`, `members`, `administrators` or `aliases`. The hostname can change between this call and a
    login, so such an entry is doubt.
- **The caller's own records.** The user record for `U` and the group records for `G` are held to stricter
  rules:
  - A group record for `G` marked `incomplete` answers not ok. A `.group-privileged` file for `G`'s name
    or gid that exists but cannot be read answers not ok.
  - A visible `hashedPassword` that is not empty and not locked answers not ok, as `alone` treats a group
    password in `/etc/group` today.
  - Question 4 below asks about the case where `/etc/gshadow` and the privileged file are treated
    differently.
- **Memberships.** These come from all of the following:
  - `memberOf` in every user record;
  - `members` and `administrators` in every group record;
  - every `.membership` file;
  - every `GetMemberships` reply.

  systemd's own membership lookup does not return `memberOf` from drop-in user records or `members` from
  drop-in group records (`shared/userdb.c:2036-2165`). nss-systemd adds a group record's `members` itself.
  The build counts all of them, under the union rule.

## The rule over the union

These conditions are today's `primaryAlone` and `alone`, over every source. `OwnGroup` answers ok, with
`G`, only where all of them hold:

1. `nsswitch.conf` passes today's rules, except that `passwd` and `group` may also name `systemd`, once
   each. A bracketed action, such as `[SUCCESS=merge]`, may follow either source.
2. Exactly one account, counted after agreeing records are joined, has the uid `U`. It has one name `N`
   and one primary gid `G`.
3. No other account has `G` as its primary gid, or `N` as its name or one of its aliases.
4. At least one group record has `G`. Every group record with `G` is named `N`, has no aliases, no member
   and no administrator but `N`, and no group password under the rules above.
5. No membership, from any of the sources above, puts any name but `N` in a group named `N` or in any
   group whose gid is `G`.
6. `G` and `U` are not synthesized ids.
7. No range in `/etc/subgid` holds `G`, as today.

## Bounds

The calls and reads are bounded as follows. Any bound exceeded answers not ok:

- **The deadline.** One deadline covers the whole userdb read: every connect, write and read. Under
  `CONTRIBUTING.md`, a value a program might want different comes from its caller. Question 5 below asks
  how the deadline reaches `OwnGroup`.
- **Sockets.** At most 32 entries in `/run/systemd/userdb`.
- **Replies.** At most 16 MiB in one varlink reply, which is systemd's own buffer limit, and at most
  65536 records in one enumeration.
- **Drop-ins.** At most 4096 entries in one drop-in folder, and at most 1 MiB in one drop-in file.

These limits follow the format and systemd's own limits. None of them is a choice a caller would make.

## Tests

Each row has a test, and each guard is seen red once by hand on a break branch. Every test runs on Linux
in CI. The test plants a root folder and fake services, so no test reads the runner's own userdb.

**The drop-in folders.**

- In each of the six folders (the ticket's four, `/usr/local/lib/userdb` and `/lib/userdb`), a planted
  `.user` with `G` as its gid answers not ok.
- A planted member in each folder's `.membership` file is seen and answers not ok.
- A `name.user` with no `<uid>.user` beside it is read.
- A `/dev/null` link does not hide the folder after it.
- A folder or file writable by its group, or owned by another user, answers not ok.
- A record that disagrees with its file name answers not ok.

**The services.**

- Each known service, served by a fake socket, gives a planted member, a second account and a group under
  another name. Each of those is seen and answers not ok.
- A service that errors, that never answers within the deadline, or that is unknown each answers not ok.
  The deadline test sets the deadline through the seam described under "Seams"; it asserts the answer,
  never the time taken.
- A Machine or NamespaceResource user with a gid other than 65534 answers not ok.
- A peer that is not root answers not ok.

**The record rules.**

- `aliases`, `perMachine` by hostname, `binding` for this machine and for another, and an `incomplete`
  group each have a row.
- A `.group-privileged` file that cannot be read has a row.
- Each of the synthesized ids has a row.

**The ok rows.**

- A host with `passwd: files systemd` and `group: files [SUCCESS=merge] systemd`, the homed account's own
  records and nothing else, answers ok.
- A host whose only extra record is an unrelated user answers ok.

**What does not change.**

- A `subid` line naming anything but `files` still answers not ok.
- `initgroups: files systemd` still answers not ok, unless question 3 rules otherwise.
- Every row in today's guards table keeps its test.

## Seams

The roots (`/etc`, `/run`, `/usr`, `/lib`) and the deadline are set by an unexported function, and only
under `testing.Testing()`, as the package's other seams are.

The varlink client is a small reader in the package. It writes NUL-delimited JSON over a Unix socket and
adds no module.

The judging (`ownGroupOf`, `primaryAlone`, `alone`) stays in a file built on every system, so its rows run
on every CI job. The reading of the folders and sockets is in `_linux.go` files.

## What `OwnGroup` still does not see

These limits are the same as today's, and the doc and the README say so:

- `ok` holds at the call. A homed or machined that starts later, a drop-in written later, or a
  DynamicUser unit started later can give the gid to another account. This is the same as an
  `/etc/group` edited after the call.
- **The pinned service list.** A service in the table whose rule changes in a later systemd is read by
  the rule written here. A future drop-in folder or a future synthesized range is not seen until it is
  added. Each systemd release that touches `src/shared/userdb*`, `src/nss-systemd` or a service in the
  table is a reason to read the table again.
- `/etc/gshadow` and the rules root keeps outside the records, as the current doc lists them.

## Questions for the ruling

Each question gives the default the build takes if the answer is not given.

1. **`/usr/local/lib/userdb` and `/lib/userdb`.** systemd reads both, and the ticket names neither.
   Reading them only narrows. **Default:** read both.
2. **Machine and NamespaceResource.** The choice is between:
   - point lookups, with every returned user checked for gid 65534, as above;
   - not ok whenever either socket is present.

   The second is the narrower choice. It also means `OwnGroup` answers not ok on every host where
   nsresourced runs (v256 on). How many hosts run it has not been checked. **Default:** point lookups.
3. **`initgroups`.** May an `initgroups` line name `systemd`, as `passwd` and `group` may? The ticket
   names `passwd` and `group` alone. **Default:** no. An `initgroups` line naming `systemd` answers not ok.
4. **The privileged file and gshadow.** A `.group-privileged` file for the gid that cannot be read answers
   not ok. Today an unreadable `/etc/gshadow` does not, and the doc names it as root's. **Default:** not
   ok for the privileged file, which is new, and gshadow as it is.
5. **The deadline.** `CONTRIBUTING.md` says a value a program might want different comes from its caller,
   with a safe default that refuses. The choice is between:
   - `OwnGroup()` keeps today's behaviour, and does not read userdb. A new
     `OwnGroupContext(ctx context.Context)` reads userdb within the context's deadline, and answers not ok
     for a context with no deadline. The widening is then opt-in, with a new line in `api/contract.txt`.
   - `OwnGroup()` reads userdb within a fixed deadline in the package.

   **Default:** the first.
