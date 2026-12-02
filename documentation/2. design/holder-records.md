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

## 4. Add to the numbers of one record, in place

`POST /records/{subject_id}/holders/{holder_id}/add`, action
`catalog.record.add`, manager call `AddToRecord(ctx, add RecordAdd)`. The body:

| Field | Meaning |
| --- | --- |
| `scope_id` | The scope of the record to change; empty for the holder's only record. |
| `adds` | A list of `{"field", "amount"}`. At least one and at most ten (`models.MaxDocFilters`). `field` is a top-level key of the record's `doc` in the alphabet of a document path, with no dot. `amount` is a whole number, negative allowed. |

`subject_id` and `holder_id` come from the path; a body that carries them is
overwritten by the path. It answers the record as the statement left it.

### One statement, so calls running together all count

The call is a single `INSERT ... ON CONFLICT (subject_id, holder_id, scope_id)
DO UPDATE ... RETURNING *` on the database, never a read followed by a write.
The database serialises two such statements on the same record, so each one
adds to the value the other left:

| Part | SQLite | Postgres |
| --- | --- | --- |
| Read a field | `json_extract(doc, '$.f')` | `(doc #>> '{f}')::numeric` |
| Set it | `json_set(doc, '$.f', COALESCE(read, 0) + ?, ...)` | `jsonb_set(doc, '{f}', to_jsonb(COALESCE(read, 0) + CAST(? AS bigint)))`, nested once per field |
| Append the change time | `json_insert(changes, '$[#]', ?)` | `changes \|\| to_jsonb(CAST(? AS text))` |
| Refuse a field that is not a number | `json_type(doc, '$.f')` is null or `integer` or `real` | `doc -> 'f'` is null or `jsonb_typeof` is `number` |

The read goes through `spec.DocPathExpr`, the builder an entry's document
filter and the migrator use. A field the document lacks counts as zero and is
created; every other key of the document is left byte for byte as the database
holds it. A record that does not exist is inserted holding exactly the amounts,
with one change time. A record that exists gets `last_updated` set and one time
appended, like any change.

### Why a field and not a path

The field is one top-level key, not a dotted path. Neither `json_set` nor
`jsonb_set` creates a missing parent object: given `a.b` on a document with no
`a`, both leave the document untouched and the count would be lost without an
error. A dotted field is refused with `ErrInvalidDocPath` (400), as is an empty
one, one outside the document-path alphabet, and more than ten fields.

### What is refused

| Case | Answer |
| --- | --- |
| Blank subject or holder, no fields, the same field twice | `ErrInvalidRecord` (400) |
| A field that is not a plain document-path word, or has a dot, or more than ten fields | `ErrInvalidDocPath` (400) |
| A field whose stored value is text, true or false, `null`, a list or an object | `ErrRecordFieldNotNumber` (400), the message ends with the field's name; nothing in the call is applied, including the other fields |
| A domain that keeps no records | `ErrRecordsNotKept` (404) |
| The holder may have only one record (`record.one_per_holder`) and has another scope | `ErrRecordHolderSpoke` (409) |

The refusal of a field that is not a number is the `WHERE` of the same
statement: when it is false no row is written or returned, and only then does
the call read the record to find which field to name. That second read is for
the message only; it never decides whether anything was written.

### What it does not promise

Two calls running together both count. The call does not tie itself to the call
that wrote the record: a host that writes a record and then adds to another can
lose the add if it stops between the two, and the catalog adds no transaction
across calls (D-79 accepts that rare miss between two calls, not inside one).
The Postgres form is written to the same shape and checked only by reading it:
the suite runs on SQLite, and `postgres_integration_test.go` has no case for it
yet.

## Not built here

Who may call these routes, the files' removal, and what a group or a holder
stands for are the host's. The catalog adds no setting, no table and no stored
value, and its blueprint is unchanged.
