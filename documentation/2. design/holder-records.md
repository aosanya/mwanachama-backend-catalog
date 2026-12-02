# Records of one holder: list, erase and trim (ISS-303)

[records.md](records.md) reads a subject's records as a whole. Three more
declared operations read and remove the records of **one holder**, so a host
can show a person their own history, remove everything of a person who
withdrew, and keep a person's history to a bounded window. Every word is the
module's own: **holder**, **subject**, **scope**, **record**.

## Exact match, nothing parsed

A holder and a scope are opaque strings, matched by equality with the stored
`holder_id` and `scope_id`. There is no prefix match, no wildcard, no split on
a separator and no reading of JSON out of either column. A holder `amina` never
matches `amina-2`, and a scope is never taken apart. A host that has several
things to say about a record puts the one that names the holder in `holder_id`
and the rest in `scope_id`, as one string it builds and reads itself.

## The key convention a host follows

When a host lands a record from a form-like source with a composite key, the key
part named `holder` is the `holder_id` and the other parts make the `scope_id`:
the parts other than `holder`, sorted by name, written `name=value` and joined
by `;`. A key with no part named `holder` is refused by the host before it
reaches the catalog. The catalog never sees the composite key; it sees the two
strings, which is why it can match them exactly. The host's writer (TD-7880)
follows this page.

## 1. List one holder's records under a subject

`GET /records/{subject_id}/holders/{holder_id}`, action
`catalog.record.list_of_holder`, manager call
`ListRecordsOfHolder(ctx, subjectID, holderID, scopeID)`.

| Parameter | Where | Meaning |
| --- | --- | --- |
| `subject_id` | path | The subject whose records to read. Required. |
| `holder_id` | path | The holder, matched exactly. Required. |
| `scope_id` | query | Only the records under this scope, matched exactly. Absent means every scope of that holder; the empty scope cannot be asked for alone, as in `catalog.record.list`. |

It returns the holder's records oldest first by `created_at`, then by
`scope_id`, each with its `doc` and `changes`, capped like every listing. A
subject or holder with no records answers an empty list. A blank subject or
holder is `ErrInvalidRecord` (400); a domain that keeps no records answers
`ErrRecordsNotKept` (404). Never anonymous, and not a read of everybody's
values: a mount grants it to the holder and whoever the host lets read that
holder's records, which is the host's to decide.

## 2. Erase every record of one holder

`DELETE /holders/{holder_id}/records`, action `catalog.record.erase_holder`,
manager call `EraseRecordsOfHolder(ctx, holderID, filePaths...)`.

| Parameter | Where | Meaning |
| --- | --- | --- |
| `holder_id` | path | The holder, matched exactly. Required; an empty holder is `ErrInvalidRecord` (400) and nothing is deleted. |
| `file_path` | query, repeated | A dotted path inside `doc` (the same alphabet as an entry's document filter, at most ten) naming a field whose value is a list of file ids. Optional. |

It deletes **every** record of that holder under **every** subject and scope,
and answers `{"count": n, "file_ids": [...]}`:

- `count` is the number of records deleted. A holder with no records answers
  `{"count": 0, "file_ids": []}`, not an error, so a repeat is harmless.
- `file_ids` holds the file ids found in the deleted records' docs, one list per
  `file_path` read from each record's `doc`, without duplicates, in the order
  the records were created (records created in the same second are ordered by
  `id`, which is arbitrary). A record whose doc lacks the path, or holds
  something other than a list of strings there, adds nothing. With no
  `file_path` the list is empty: the catalog cannot tell a list of file ids from
  any other list of strings, so the caller names where they are. The catalog
  never reads or removes the files themselves; removing them is the host's step.

### How an erase differs from the entry soft delete

`catalog.entry.delete` marks an entry deleted and **keeps its row**, so its slug
cannot be reused and its content can be recovered. An erase **deletes the rows**
and keeps nothing: no tombstone, no copy of the doc, no list of change times. A
record erased is gone from every later listing, count and tally. It runs in one
transaction and repeats until no record of the holder is left, so a record
written while the erase ran is erased with it and its file ids are returned.
The caller's right to erase is the host's to check: the catalog has no auth
model, and a mount grants this action to no ordinary reader.

## 3. Trim a holder's records to the newest N of a group

`POST /records/{subject_id}/holders/{holder_id}/trim`, action
`catalog.record.trim_holder`, manager call
`TrimRecordsOfHolder(ctx, trim RecordTrim)`. The body:

| Field | Meaning |
| --- | --- |
| `group_path` | A dotted path inside `doc` naming the field that makes the group. Required, same alphabet as above. |
| `group_value` | The value that field must equal, exactly, as text. Required and not empty. |
| `keep` | How many of the group's records to keep. A whole number of at least 1, else `ErrInvalidRecord` (400). |
| `file_paths` | As `file_path` above: where the dropped records' file ids are. Optional. |

`subject_id` and `holder_id` come from the path; a body that carries them is
overwritten by the path.

The group is one holder's records under one subject whose `doc` holds
`group_value` at `group_path`, compared as text through the same path
expression an entry's document filter uses (on SQLite the value is cast to
text first, so a number such as `3` matches `"3"` there as it does on
Postgres). Records of other holders, other subjects, or other values
at the path, and records with no value at the path, are never touched. Within
the group the **newest** `keep` stay, newest meaning the latest `last_updated`,
then the latest `created_at`, then the greater `id`. A record sent again under
its own key moves its `last_updated`, so it counts as newer than one never
resent. Timestamps have one-second resolution and `id` is random, so of
records written in the same second the ones kept are arbitrary; a host that
needs a strict order must not land two records of one group in one second. The
rest are deleted for good, and the answer is the same `{"count", "file_ids"}` as
an erase, with the file ids of the dropped records listed newest first. A group of `keep` or fewer records answers
`{"count": 0, "file_ids": []}`.

### Its own call, not part of the write

The trim is **not** done inside `PutRecord`. `PutRecord` is the host's upsert and
stays one row in one transaction with no setting to read; the window's size (`keep`)
is a number the host holds and may change at any time, and the catalog has no
word for what the group means. The host calls the trim after each record it
lands. A trim that fails leaves the record landed, only the window briefly over
size, and the next trim catches up. Two writes landing together may each trim:
each keeps the newest `keep` it can see, and the group settles at `keep` when
both have finished. A trim is idempotent.

## Not built here

Who may call these routes, the files' removal, and what a group or a holder
stands for are the host's. The catalog adds no setting, no table and no stored
value, and its blueprint is unchanged.
