# OwnGroupContext and systemd's userdb

Status: shipped. `OwnGroupContext(ctx)` reads systemd's userdb as this doc says, by the context's
deadline. `OwnGroup()` does not read it, and answers not ok wherever `nsswitch.conf` names `systemd`, as
it did before. Each rule below is a rule of `userdb.go` and `userdb_linux.go`, by the number it has here,
and each has a row under "Tests".

## What it adds, and what it leaves

`OwnGroup` answers ok only where `nsswitch.conf` names `files` and no other source for `passwd`, `group`,
`initgroups` and `subid`. Many distributions ship `passwd: files systemd` and
`group: files [SUCCESS=merge] systemd`, so on those hosts it always answers not ok.

`OwnGroupContext` takes `systemd` beside `files` for `passwd` and `group` alone. On a host whose `passwd`
or `group` line names `systemd`, it reads every record of the userdb that could bear on the account,
adds them to the records of `/etc`, and judges them together under "The rule over the union". If a
source cannot be read in full by the deadline, the answer is not ok. Where neither line names `systemd`,
it reads no userdb and answers as `OwnGroup` does.

What stays as it is:

- `subid` names `files` alone, or the answer is not ok. No source but `files` is read for subid.
- `initgroups`, where the file names it, names `files` alone. `initgroups: files systemd` answers not ok.
- Every other source (`sss`, `ldap`, `nis`, `compat`, `altfiles`, `mymachines` and the rest) answers not
  ok, on any of the four lines.
- The rules on `/etc/passwd`, `/etc/group` and `/etc/subgid` do not change.
- A context with no deadline answers not ok, reading nothing: a service that never answers would hold
  the program for ever.
- Off Linux `OwnGroupContext` answers 0, false, nil and reads nothing, as `OwnGroup` does.

The facts below are from systemd's source at main
`cfd0b31b723b81d8ab5a64d1bebde64680e16201`, compared with the tags v254 to v258. Paths are under `src/`.

## The principle: what is seen, and what is read

nss-systemd does not merge its sources. It takes the first reply that arrives, drops the rest, and never
reports a conflict (`shared/userdb.c`, `userdb_process`). The record a login gets can differ from one
call to the next. `OwnGroupContext` does not model that race. It keeps two sets.

**The union** is every record of every source the build reads: the files, every drop-in whether it is
masked or not, and every service whether nss-systemd asks it or not. A rule that refuses (rules 3, 4's
shape, 5 and 7) reads the union. Each such rule holds less often as records are added, so reading a
record nss-systemd would skip can only turn ok into not ok.

**The seen records** are the records the system's own lookup returns: a line of `/etc/passwd` or
`/etc/group`; a drop-in a lookup by id reads, named by its id, the first of that name in systemd's order,
and not masked; or a record returned by a service nss-systemd asks. A rule that needs a record to be
there (rule 2's account for `U`, rule 4's group for `G`) is met only by a seen record. A record
nss-systemd never returns can therefore never make the answer ok.

| Source | Seen | In the union | Its row |
|---|---|---|---|
| `/etc/passwd`, `/etc/group` | yes | yes | "files alone, with nothing of the userdb there" |
| a drop-in named by its id, first of its name, not masked | yes | yes | "the group only in `<folder>`, by its gid", one per folder |
| a drop-in named by its name | no | yes | "the group only in a drop-in named by its name" |
| a drop-in masked by a `/dev/null` link in a folder before it | no | yes | "the group in a drop-in masked by a link to /dev/null in a folder before it"; "another account of the gid in a drop-in masked before it, read all the same" |
| `io.systemd.Multiplexer`, `io.systemd.NameServiceSwitch`, `io.systemd.DropIn` | no | yes | "the group only in the Multiplexer's records"; "... the DropIn service's records"; "... the NameServiceSwitch service's records" |
| `io.systemd.DynamicUser`, `io.systemd.Home` | yes | yes | "the group only in Home's records"; "the group only in DynamicUser's records" |
| `io.systemd.Machine`, `io.systemd.NamespaceResource` | yes, of the shape rule 8 holds them to | yes | "Machine with a user of the uid whose gid is not 65534"; "NamespaceResource with a group of the gid with a member" |

## The sources

### 1. The drop-in folders

These are the five folders of `USERDB_DROPIN_DIR_NULSTR` (`shared/userdb-dropin.h:8-14`), and
`/lib/userdb`, which v254 adds on split-usr builds, in systemd's order:

1. `/etc/userdb`
2. `/run/userdb`
3. `/run/host/userdb`
4. `/usr/local/lib/userdb`
5. `/usr/lib/userdb`
6. `/lib/userdb`

A folder that is a link to one already read, as `/lib` to `usr/lib` on a merged-usr host, is read once.

In each folder the build lists every file with one of these suffixes, and reads them as follows:

- `.user` and `.group`: read, whatever the stem. systemd's enumeration lists only stems that are numbers
  (`shared/userdb.c:1331-1340`), but a login by name finds `name.user`, so the union holds it. It is
  seen only where its stem is its id in decimal with no leading 0, as a lookup by id reads `<id>.user` or
  `<id>.group`. A record with a `status`, a `secret` or a `privileged` key, whatever its value, `null`
  too, is in the union but never seen: systemd's drop-in loader allows no `status` or `secret` section,
  and nss-systemd looks up by id with `USERDB_SUPPRESS_SHADOW`, which allows no `privileged` one
  (`shared/userdb-dropin.c`, `nss-systemd/userdb-glue.c`), so it refuses such a drop-in whole.
- `.membership`: its stem, `user:group`, is the membership. The file is not opened.
- `.group-privileged`: only `G`'s own, `<N>.group-privileged` and `<G>.group-privileged`, is opened, once
  `N` and `G` are known, and only its `privileged` section's `hashedPassword` is read, as systemd takes
  that key alone from such a file. No other group's is opened.
- `.user-privileged`: never opened.

systemd lets an earlier folder mask a later one: a link to `/dev/null` masks its name in every folder
after it (`basic/fileio.c`, `search_and_fopen_nulstr`; `conf-files.c`). A masked record, and any record
of a name an earlier folder already gave, is in the union but not seen.

Any of these answers not ok:

- A folder that cannot be opened or listed for a reason other than its absence.
- A folder or a file that does not pass the walk under "The walk".
- A `.user` or `.group` whose record's id, for a stem that is an id in decimal with no leading 0, or
  `userName` or `groupName`, for any other stem, disagrees with its stem. systemd refuses such a record
  (`shared/userdb-dropin.c:96-100,240-244`).
- A `.membership` stem that is not one `user:group` with both names.
- A file that cannot be read, that is not JSON, or whose record "Reading a record" refuses.
- `G`'s own `.group-privileged` that cannot be read, or that holds a password neither empty nor locked.
- A bound under "Bounds" passed.

### 2. The varlink services

These are the entries of `/run/systemd/userdb`. nss-systemd talks to each socket on its own, and never to
the Multiplexer, because it always excludes NSS (`nss-systemd/userdb-glue.c:16-30`;
`shared/userdb.c:690-757`). The build talks to every socket there, and each must be one of these:

| Service | Made by | Enumerates | nss-systemd asks it | The build's calls |
|---|---|---|---|---|
| `io.systemd.Multiplexer` | systemd-userdbd | yes | no | point lookups and enumeration |
| `io.systemd.NameServiceSwitch` | userdbd (a link to the Multiplexer) | yes | no | point lookups and enumeration |
| `io.systemd.DropIn` | userdbd (a link to the Multiplexer) | yes | no | point lookups and enumeration |
| `io.systemd.DynamicUser` | PID 1 | yes, the users allocated now | yes | point lookups and enumeration |
| `io.systemd.Home` | systemd-homed | yes | yes | point lookups and enumeration |
| `io.systemd.Machine` | systemd-machined | no | yes | point lookups alone |
| `io.systemd.NamespaceResource` | systemd-nsresourced (v256 on) | no | yes | point lookups alone |

An entry by any other name is unknown, and answers not ok: homed's `io.systemd.Home.<suffix>` instances,
and any service a later systemd adds, until it has a row here with its rule read from systemd's source.
An entry that is not a socket answers not ok.

**The point lookups**, made of every service, in two rounds. The first finds the account for the
effective uid `U`:

- `GetUserRecord {uid: U}`

The second uses the name `N` and primary gid `G` the union then gives the account:

- `GetUserRecord {userName: N}`
- `GetUserRecord {uid: G}`, a user whose gid is absent and so is its uid (`shared/user-record.c:2106-2112`)
- `GetGroupRecord {gid: G}`
- `GetGroupRecord {groupName: N}`
- `GetMemberships {groupName: N}`

After the second round the union must still give `U` the same `N` and `G`, or the answer is not ok.

**The enumerations**, made in the first round of each service that enumerates: `GetUserRecord {}`, to
find every user whose primary gid is `G`, since no call filters on gid; `GetGroupRecord {}`; and
`GetMemberships {}`.

Each call names its socket's service in `service`, sets `more` for an enumeration alone, and reads
replies up to the one with no `continues`.

**Errors from a service.** Only `io.systemd.UserDatabase.NoRecordFound`, as the first and only reply,
means no record. Each of these answers not ok:

- any other error reply, among them `EnumerationNotSupported`, `ConflictingRecordFound` (which systemd's
  own client folds into no record), `NonMatchingRecordFound`, `ServiceNotAvailable`, `BadService` and a
  method the service does not know;
- a connect that fails, a stale socket among them;
- a peer that is not uid 0 by `SO_PEERCRED`;
- a reply that is not JSON, or whose record "Reading a record" refuses, or a GetMemberships reply
  without both names;
- a reply to a point lookup that is not the record asked for, by the name or id it asked;
- a reply with `continues` to a call that did not set `more`;
- the deadline passing.

### 3. The ids nss-systemd synthesizes

nss-systemd and its client make some records with no file and no service. The answer is not ok where
`G` or `U` is one of these:

- 0 (root);
- 65534 (nobody), whether or not `/etc/systemd/dont-synthesize-nobody` exists;
- the foreign range, 0x7FFE0000 to 0x7FFEFFFF (`shared/userdb.c:1027-1034`, from v258).

None of these is an account's own group.

## The walk

Every folder and file the build reads, and every socket's folder, is walked from `/` as `Path` judges it
with `Who{RootOnly: true}`: each folder from `/` down and the name itself owned by root and writable by
no group and no other account. That covers:

- each drop-in folder and every folder above it;
- each drop-in file;
- `/run/systemd/userdb` and every folder above it;
- the folder each socket is in, once its links are followed;
- where a drop-in folder or `/run/systemd/userdb` is not there, the deepest folder on its way that is,
  as only an account that can write that folder can make it.

A link on the way is followed, as systemd follows it. The folder the link is in is walked, as only an
account that can write that folder can change it, and its target is walked in turn, from `/` or, where
it is relative, from the link's folder. The target is followed as the kernel follows it, uncleaned: each
`..` steps up from the folder reached so far, never over a link not yet followed, and a name below one
that is not a folder answers not ok. At most 40 links are followed on one path. A socket's owner must be
uid 0, and so must its peer.

A folder its group can write, anywhere above a drop-in, a link's target or a socket, is a grant to that
group, and answers not ok.

## Reading a record

These rules hold for drop-ins and replies alike. Anything outside them answers not ok:

- The JSON is valid UTF-8, holds no key twice and nests no deeper than 64 levels, far more than
  any record of systemd's has.
- Every uid and gid is an integer from 0 to 4294967294, and not 65535, which systemd refuses.
- **User records.** The build reads `userName`; `aliases` (v258), every other name it answers to;
  `realm`; `uid`; `gid`, which is the uid where it is absent; and `memberOf`, as a list or as one string.
  A user record with no `uid` answers not ok.
- **Group records.** The build reads `groupName`; `aliases` (v262); `realm`; `gid`; `members`;
  `administrators`, counted as members; and the `privileged` section's `hashedPassword`. A group record
  with no `gid` answers not ok.
- **Names.** A record's names are its `userName` or `groupName` and each alias, and where it has a
  `realm`, each of those with `@` and the realm after, as `user-record.c` and `group-record.c` match a
  name. A record that names a realm in more than one section, at the top, in `perMachine` or in
  `binding`, has each realm's names: a name more only refuses more.
- **`binding`.** Only the entry keyed by this host's machine id applies, as systemd applies it. The build
  reads `/etc/machine-id` for that: 32 lowercase hex digits. Where a record has a `binding` or
  `perMachine` section and the id cannot be read, the answer is not ok.
- **`perMachine`.** An entry that matches by `matchMachineId` or `matchNotMachineId` is judged against the
  machine id, as systemd judges it, and applied where it matches. An entry that sets `uid`, `gid`,
  `memberOf`, `members`, `administrators`, `aliases` or `realm` and matches by `matchHostname`,
  `matchNotHostname` or by nothing answers not ok: the hostname can change between this call and a
  login. Such an entry that names a machine id other than as `/etc/machine-id` holds one, 32 lowercase
  hex digits, answers not ok too: systemd reads an id in capitals or as a UUID as well
  (`sd_id128_from_string`), which a compare of strings would miss. A list an entry sets is added to the
  record's, never put in its place, so it can only refuse more.
- **`incomplete`.** A group record for `G` a service marks incomplete answers not ok.
- **Passwords.** A `hashedPassword` that is not empty and not led by `!` or `*` is a password, as a
  group password in `/etc/group` is.
- **Memberships** come from every user record's `memberOf`, every group record's `members` and
  `administrators`, every `.membership` file and every `GetMemberships` reply. systemd's own membership
  lookup does not return the first two from drop-ins (`shared/userdb.c:2036-2165`), and nss-systemd adds
  a group record's `members` itself. The build counts all of them, under the union.

## The rule over the union

`OwnGroupContext` answers ok, with `G`, only where all of these hold:

1. `nsswitch.conf` passes `OwnGroup`'s rules, except that `passwd` and `group` may also name `systemd`,
   once each, after `files` or before it. A bracketed action may follow either source. One that a source
   follows may hold only `SUCCESS=return`, `SUCCESS=merge`, `SUCCESS=continue`, `NOTFOUND=continue`,
   `UNAVAIL=continue` and `TRYAGAIN=continue`, in that spelling, so each answer but a record found asks
   the next source: `files [NOTFOUND=return] systemd` would never return a record of systemd's that the
   union holds as seen, and answers not ok. After the last source, any action may follow.
2. Every user record with the uid `U` agrees on its `userName` `N`, has no alias, and agrees on its gid
   `G` after the gid's default, and at least one of them is seen. These are the fields compared; two
   records for `U` that differ in any of them answer not ok.
3. No user record with another uid has `G` as its primary gid, `N` as one of its names, or `N` in its
   `memberOf`. Here and in rule 5, `N` is each name of each record of `U` and of `G`, `N@realm` too
   where one of them names a realm; but a member of `G` must be `N` itself.
4. At least one seen group record has the gid `G`. Every group record with `G` is named `N` alone, with no
   alias, no member and no administrator but `N`, no password and not incomplete.
5. No membership puts a name but `N` in a group named `N`, and no group named `N`, of any gid, has a
   member but `N`.
6. `G` and `U` are not synthesized ids.
7. No range in `/etc/subgid` holds `G`, as for `OwnGroup`.
8. Every user record `io.systemd.Machine` or `io.systemd.NamespaceResource` returns has gid 65534 and no
   `memberOf`, and every group record either returns has no member and no administrator. Neither
   service enumerates, so neither can list every user whose primary gid is `G`; their records are made
   from uid ranges, and the source fixes their shape:
   - machined serves users `vu-<machine>-<uid>` and groups `vg-<machine>-<gid>`, only for host ids of
     0x10000 and above, every user with gid 65534 (`machine/machined-varlink.c:56,88,256`);
   - nsresourced serves users `ns-<name>-<n>`, each with gid 65534, and groups at `start_gid+n`
     (`nsresourced/nsresourcework.c:114,131,245,261`);
   - both answer `NoRecordFound` to every `GetMemberships`.

   A record of another shape means the service has changed, and the answer is not ok.

## Bounds

Any bound passed answers not ok:

- **The deadline.** The context's deadline covers the whole userdb read: every connect, write and read.
  A context with no deadline, or one already done, answers not ok.
- **Sockets.** At most 32 entries in `/run/systemd/userdb`.
- **Replies.** At most 16 MiB in one varlink reply, systemd's own buffer limit, and at most 65536 replies
  to one call.
- **Drop-ins.** At most 4096 entries in one drop-in folder, and at most 1 MiB in one drop-in file.

These follow the format and systemd's own limits. None of them is a choice a caller would make.

## Tests

The rule over the union, the reading of a record and the varlink framing are in `userdb.go`, built on
every system, so their rows run on every CI job. The reading of folders and sockets is in
`userdb_linux.go`, and its rows plant a root folder of their own under `/tmp` with fake services on Unix
sockets below it, so no row reads the runner's own userdb. A row's root is walked with the default `Who`
and its sockets' owner and peer must be the test's own uid; a program walks `/` with
`Who{RootOnly: true}` and trusts uid 0 alone. Each guard was broken on a branch of CI's, and the pull
request that added this code cites, by run, the rows each break turned red, and names the rows no
break reached.

- `TestUserdbsRuleOverTheUnionNeedsASeenRecordAndRefusesOnAnyRecord`: rules 2 to 6 over unions built by
  hand, a seen and an unseen record for each existence rule, and each refusal by an unseen record, by
  `N` and by `N@realm`.
- `TestUserdbRecordsAreReadAsSystemdReadsThemOrRefused`: each rule of "Reading a record", the fields
  read, the gid's default, `memberOf` as a list or a string, no `uid`, no `gid`, ids out of range, a key
  twice, bad UTF-8, nesting, `perMachine` and `binding` for this machine, another one and none, a
  machine id in capitals or as a UUID, `realm`, and passwords.
- `TestUserdbCallsAndRepliesAreVarlinks`: the bytes of each call, and the replies read and refused.
- `TestOwnGroupContextTakesSystemdBesideFilesForPasswdAndGroupAlone`: rule 1, a userdb that cannot be
  read, an action before `systemd` that returns and one that goes on, `initgroups` and `subid` naming
  `systemd`, `subgid`, `OwnGroup` still refusing `systemd`, and a
  context with no deadline or done.
- `TestOwnGroupContextReadsTheUserdbAsSystemdDoesAndRefusesWhatItCannotTrust`, on Linux: a row for each
  line of the table under "The principle"; each drop-in folder, ok with `G` alone there and not ok with
  another account of `G` there; masking; links to a file and to a folder, a link through a link and `..`,
  and one to `..` below a file; `U` alone in a drop-in, and it or `G` with a `status`, `secret` or
  `privileged` key, `null` too; a group-writable folder above a drop-in folder, a link's target and the
  services' folder; a drop-in folder or file others can write; no `uid`, no `gid`, a stem that disagrees
  and two records of `U` that disagree; `perMachine` for this machine and another; `.membership` files,
  and one and a `memberOf` in `N@realm` beside Home's account at a realm; `G`'s own `.group-privileged` by
  gid and by name, and one that cannot be read, beside another group's and a `.user-privileged` that are
  never opened; and for the services, rule 8 in each direction, an error, another uid than asked,
  `continues` unasked, the deadline, an unknown service, a file that is not a socket, and a socket not
  root's.
- `TestOwnGroupContextOnThisMachineIsTheEffectiveGroupOrNoneByItsDeadline`, on Linux: the runner's own
  records, answered by the deadline with no error.
- `TestOwnGroupContextIsNoneOffLinux`: `OwnGroupContext` answers 0, false, nil off Linux.

## What OwnGroupContext still does not see

- `ok` holds at the call. A homed or machined that starts later, a drop-in written later, or a
  DynamicUser unit started later can give the gid to another account, as an `/etc/group` edited after
  the call can.
- **The pinned service list.** A service in the table whose rule changes in a later systemd is read by
  the rule written here. A future drop-in folder or a future synthesized range is not seen until it is
  added. Each systemd release that touches `src/shared/userdb*`, `src/nss-systemd` or a service in the
  table is a reason to read the table again.
- `/etc/gshadow` and the rules root keeps outside the records, as the README lists them. An unreadable
  `/etc/gshadow` still answers as it does for `OwnGroup`; only `G`'s own `.group-privileged`, which is
  new, answers not ok when it cannot be read.

## The ruling

The design put five questions, and the ruling answered each:

1. **`/usr/local/lib/userdb` and `/lib/userdb`** are read, as systemd reads them.
2. **Machine and NamespaceResource** are asked by point lookups alone, and held to rule 8.
3. **`initgroups`** names `files` alone.
4. **`G`'s own `.group-privileged`** that cannot be read answers not ok; `/etc/gshadow` stays as it is.
5. **The deadline** comes from the caller: `OwnGroup()` is unchanged, and `OwnGroupContext(ctx)` reads
   userdb by the context's deadline, answering not ok for a context with none. It has its own line in
   `api/contract.txt`.
