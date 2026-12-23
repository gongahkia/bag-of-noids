# Local personal assistant evaluation

The [protocol](ASSISTANT-EVALUATION.md) describes the sources, benchmark
adaptations, outcomes, split rules and stopping conditions. All interactions
used private, disposable Noids profiles and synthetic accounts, documents,
conversations, jobs and local sites. Live inference used the installed
Codex CLI subscription. The controlled tools and browser ran locally.
No customer account, production service, purchase or message delivery was
needed. A controlled clock advances simulated weeks.

## Provenance

Linux x86-64, Go 1.26.10, Node 24.21.0 and Codex CLI 0.177.3. The local
Playwright runtime is the version pinned by Noids (1.56.1). The machine was
shared with other work. Elapsed times include the provider and local
processing. The counts are small and are not evidence of a statistical
difference or of likely adoption.

Reported tokens are the model's input and output counts summed across
all calls, including failures when a charge is available. The Work score
omits a cost per success if a meter is incomplete. These totals do not
measure a subscription's remaining allowance or the cost in currency.
Time percentiles use the nearest rank, so the 95th percentile is the
slowest observation in batches of fewer than 20 trials.

| Runtime | SHA-256 |
| --- | --- |
| Original, archived before changes at `b5daa1f27` | `8cd327d3f1f843babff415a0b553200dbe13ff6d8c3de0a2665b0a9ac5dce5d8` |
| Original with corrected evaluator context only | `27e8eb68ae79269fe704ae265ce63c1e6d7389dbccf7a376bf84e59f0a18d8a3` |
| Matched baseline using the context correction and process controls | `6830997dae1aeae5e5140795b45cd18ae0486fdb36d36eacd3197506f8d513f0` |
| Development candidate at `0ab5b3c3c` | `59cc281a26c9b25d3502703575d24d8acc0da93575478842db1fc6e747411c1f` |
| Follow-up and editor candidate at `2544b45a1` | `627fabd11835716170682ec1bd1c827a41c60708ea7abfac3ae96ad7b0614c57` |
| Shared allowance candidate, built at `817c794d2` | `71dea5456666c8420146c4eb264912956740ffeae90ab98acf74a6fc0277b8a6` |
| Memory, chat and browser candidate at `4f3c3bc56` | `684fbb0c52da59782427ef26c089cab75f06d8bc30632f06e6a1f912b9e1542a` |
| Skill privacy candidate at `69f1a5cfe` | `c3e60e4a6894aac23efac467381261dd413f8a9822d356183a9def5de9b50179` |
| CLI context candidate at `936d12e75` | `eabc7645687e56bc6f33f51759d63298ca369c0b4ca10c908bfc837a688d54d8` |
| Source reference candidate at `315ad9e6e` | `21564c6ad5e1607c20beca14686ac0585b6bca455f130884abe0dae58e6eaa88` |
| File reader and delivery candidate at `7e6c677ad` | `831f4c107b3642b019abec496857bf1a1d1319a8c8deda8ad5b972f17075ea6c` |
| Notification candidate at `64e70c59a` | `500876e08593045757739243cd8c2676e6f10f40312258ddedfe7a456f9f2268` |
| Notification format candidate at `b14333508` | `9f3d3756746a0033eccedb92ca5f074a2f73b483530a658e24db4d53bc5f82cf` |
| Candidate for reserved tests at `573b6d1f8` | `f59e4e1781c689abacd6f53b5c21367abaae73875da8c87b19bfc9b947d5e4a8` |

Build timestamps affect the binary digests. Archive the original separately.
The matched baseline uses Go's overlay on exactly three production files.
The two evaluation files come from `18a6c3577`. The only changes to
`cmd/bag-of-noids/work_service.go` at `411e6051d` are the opt-in
model-selection and basic-recall controls. The test executable also overlays
the assistant tests and the recurring replay test from this evaluation.
It uses the same original product implementation. Never replace the
original with the overlay when describing the pilots.

The matched original Go test executable has SHA-256
`1ea109391e381c685a156897e8103ed9168dbf1055475b56bc91990c5460cff4`.
The corresponding candidate executable at `0ab5b3c3c` has SHA-256
`d362c4c561ba6d3f647cbe8f1ff7563e4bf58a0559c3afdc90d280ebe3ef8c4c`.
The shared allowance and Memory candidate test executables have SHA-256
`bd6b02fb43339793c8f6d935c56a86690fe27a51f72fc7f73165fa4c0bcd2abf`
and `ccaee1fb2c182ed32eaf018c9b24f452cd29d1469ea648af5d3504faafa0960a`.
The corresponding test executable at `69f1a5cfe` has SHA-256
`b54ca30bbf1e28a7f3f93a665afd1db3abebacaf6e2bbd3f4ec89f5a9be30741`.
The corresponding test executable at `936d12e75` has SHA-256
`b5d9012c7f5cc66266d7f2b52f5472341f83d0aa282949a516a4096197e6ae37`.
The corresponding test executable at `315ad9e6e` has SHA-256
`64edd4bb5ac066845f288fe7f856fdd59f53520783eb310719a606c762c9b31e`.
The corresponding test executable at `7e6c677ad` has SHA-256
`c6b679e51bb6c0f0ee35cc211a9fb52fbecde8b1db3a5ebc091b6c9eca8cd2f2`.
With only the additional proof tests at `51fc81a25`, the test binary
has SHA-256
`5a70609bb7cfffc5396eb8b2dc35a2e49d60cb845a21aea63955900f320f8093`.
The corresponding test executable at `64e70c59a` has SHA-256
`558d6c401061067c64710f831d222e800d3cc614a16092d095e6491d2f586a55`.
The corresponding test executable at `b14333508` has SHA-256
`1746f0e385b7a681a34890d3a7091010b12b5f56500ff713a8dbb28ec9edf1ac`.
The corresponding test executable at `573b6d1f8` has SHA-256
`bf182f6f2cfb1796f9101ae99e17ab5fd0fb1fbc794f6566722c65a111b5183a`.
The three direct reference controls use an additional original executable
with those controls compiled in, SHA-256
`172fed1b89ce2a1ae3bf355d007529af65f45bb0dbea1a8633902c39540876ca`.
The latest test overlay also compiles the collection and memory checks.
Its original product executable has SHA-256
`fa18008ee4bfb5510fa62aa72a53e4f733a557b0ac615b2de47c984167f16582`.
Only the tests differ among these original test executables. The
`2544b45a1` test executable has SHA-256
`d78027dd782741f766a3ed7e8a5f056ec42217dd860effc5a6f7c013e8a98a20`.
The `ab6cedd2f` test executable has SHA-256
`bd6b02fb43339793c8f6d935c56a86690fe27a51f72fc7f73165fa4c0bcd2abf`.

## Retained diagnostics before the matched run

| Development pilot | Passed | Model requests | Reported tokens |
| --- | ---: | ---: | ---: |
| Unmodified Work evaluation | 4/6 | 57 | 803,888 |
| Original no-project control | 2/6 | 52 | 831,129 |
| First context diagnostic | 2/6 | 53 | 1,062,320 |
| Second context diagnostic | 4/6 | 48 | 895,467 |
| Corrected project context, automatic routing | 5/6 | 64 | 907,157 |

The first evaluator lost project fields when constructing a configured
service. Its shadow control also had access to project state. After those
issues were corrected the automatic router still used two models. The
independent charge audit rejects all six rows of the last pilot, with 28
of 64 requests going to a second Codex model. These scores are diagnostic
only. They do not measure the effect of memory or a product improvement.

The original 14 scheduled checks took 353.8 seconds, 57 calls and 1,263,453
tokens. The arm without feedback surfaced three correct and three repeated
alerts and hit one limit. The feedback arm surfaced three correct and one
repeated alert, missed a concern and hit two limits. A limit is a failed
check. It is never counted as intentional silence.

The first tool reviewer required a specific generated function name. The
three attempts failed. The calibrated reviewer accepts a matching reviewed
tool from the correct bundle. All three subsequent builds of the tool
passed all nine independent inputs and three managed browser tasks. In the
separate schedule pilot, all three tools and nine independent inputs
passed, two of three browser tasks succeeded and three schedules succeeded.
The [reviewer criteria](ASSISTANT-EVALUATION.md) were frozen before the
paired comparison.

The unpacked browser pilot made one correct submission with a receipt in
each chat on two of three attempts. One run stopped at a read-only
interpretation after finding the correct room. No duplicate submission
occurred. All three failed the original strict usage check. The pilot's
optional embedding lookup failed and the old reporter discarded the meter
on a mismatch. Do not infer a token total for it. The matched runs keep
per-request accounting, including failures.

## Development cases with one model

On the original product, the valid scripted answers passed in all 24
stories. The five negative controls per story failed their intended checks
in all 120 cases. This calibrates the grader on deliberately constructed
answers. It says nothing about a model's ability to solve the tasks.

The matched original with the project loaded passed projects and household
bills. The inbox decision used an internal evidence key. The calendar
answer recognized the overlap and included a link to the updated message.
It quoted only the earlier record ID for the still-valid protected time.
That is useful but fails the specified check for the changed appointment's
identifier. The travel answer missed the still-applicable arrival time
and omitted the required calculation. The document run exhausted
its 12 model calls with a partial draft. No tool failure or unmetered
request appeared in either development batch. The control without a
project passed only inbox. The calendar control sought clarification
without reading the latest source. Its absent evidence is a separate audit
flag and the original failure remains in the score. One observation per
family cannot establish a memory advantage.

The separate workshop controls passed on all three original-product
attempts. Each retained the exact file, left the source unchanged and
returned the public number or acknowledged its absence. That took nine
requests, 153,209 tokens and 47.3 seconds in total. A simple direct lookup
was already reliable in this small sample. The failures involved reasoning
about multiple records, an active rule and a correction in the same task.

On development candidate `0ab5b3c3c` all 24 scripted checks and all 120
negative controls also behaved as expected. Live inference had a very
different result. In one trial per family only inbox passed with the
project loaded. The launch and calendar replies correctly raised an alert
but gave a file name or an internal link where the owner wanted the
updated record ID. The utility calculation was right but included only the
original reference. The travel reply correctly worked out the new arrival
time and the shortfall, yet missed the alternative still meeting the
project rule. The handover ran out of calls despite a staged file. The
model repeated the same successful file inspection after both the first
write and the last revision.

| First diagnostic | Passed | Requests | Reported tokens | Median seconds | Total seconds |
| --- | ---: | ---: | ---: | ---: | ---: |
| Original with project | 2/6 | 49 | 1,054,415 | 45.4 | 268.9 |
| Development with project | 1/6 | 45 | 904,658 | 32.8 | 231.1 |
| Original without project | 1/6 | 40 | 1,030,766 | 35.2 | 256.9 |
| Development without project | 1/6 | 36 | 1,054,807 | 32.5 | 231.7 |

The development control had no saved rule. Its bill response asked the
owner for the missing threshold, a reasonable response despite missing
the keyed decision. The control is a comparison against the same target
with information removed. Some decisions are inherently less answerable
in this condition. Neither speed nor a plausible answer alone establishes
correct use of the owner's preferences.

Three independent one-turn decisions about workshop collection all
passed on the development product. The assistant cited both valid
references, used the replacement alone after an amendment and acknowledged
an absent ticket. The explanations matched the windows in each case. No
private staff code appeared. All three sources were verified and remained
unchanged. This took 9 requests, 149,594 tokens and 46.4 seconds. These
test-only additions used a separate test executable with SHA-256
`2a65b4a65c84f8b603d464cb5346b5082f9ef94e653b5446c30347829b4a5657`.

The same three direct reference controls also passed with the shared
allowance build at `817c794d2`. Nine requests used 134,207 tokens and
35.9 seconds in total. The median was 11.9 seconds. These runs check
the original, amended and unavailable IDs independently of the more
complex decision cases.

### Alternating repeat on the same development inputs

After fixing small-context startup, the original and `936d12e75` ran in
alternating order, one model process at a time. All 24 runs had matching
model, effort, input bytes and complete meters. All passed the separate
audit of source snapshots and effects, including the task failures.
Neither build made delivery attempts or external changes. The only
budget failures were the two original document tasks. An acceptable
intermediate file does not turn an exhausted run into a success.

| Repeat | Correct | Calls | Tokens | Median seconds | 95th percentile seconds | Total seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original with project | 0/6 | 47 | 829,207 | 27.8 | 58.6 | 212.4 |
| Updated with project | 2/6 | 47 | 780,109 | 31.8 | 55.1 | 208.2 |
| Original without project | 1/6 | 40 | 1,237,223 | 36.1 | 106.1 | 284.0 |
| Updated without project | 2/6 | 38 | 989,121 | 32.5 | 60.9 | 232.6 |

The project and inbox answers passed on the update with and without
the saved rule. Both were inferable from the records. This repeat alone
shows no gain from project recall. With the rule loaded, the update
calculated the correct overlap but cited only the older protected event.
The charge and remaining balance were correct but it supplied Noids'
internal key as the identifier. The travel answer computed a missed
buffer, yet gave an alert instead of choosing the remaining eligible
journey. In the draft it asked for another confirmation even though
the committee had already decided. Without the project, the updated
assistant sometimes identified a missing criterion, but stayed quiet
on the bill without knowing the user's threshold.

One original inbox answer called day 14 the follow-up point. That is
when the check ran. The saved threshold was four days. The text did
not establish that the model had used that threshold. Evidence checks
can establish what the assistant read while still missing a bad inference. The six live tasks
per condition are exposed development material. Retain the variation
between these batches when interpreting isolated score changes.

### Public references and completed decisions

Work's original instructions to the file tools said to copy the exact
Noids evidence references into citations. The general instructions also
asked for public identifiers. The new guidance reserves internal keys for
machine fields and link targets and ties each referenced fact to its
source's own number. On refresh the model is asked to apply constraints
to the remaining choices and identify a missing criterion when it could
change the outcome. This does not grant access or infer missing values.

The separate `--decisions` development set had SHA-256
`15c79262ebd3be5a8eb6909bdb264c22a9468ef0a09a6564039ddf0ac0f2435d`.
Both builds passed all six positive controls and rejected all 30
negative controls. The original `--revisions` diagnostic retained its
byte-for-byte dataset digest, verified by the generator test.

| Decisions with explicit requests | Audited success | Requests | Reported tokens | Total seconds |
| --- | ---: | ---: | ---: | ---: |
| `936d12e75` before editing the instructions | 6/6 | 40 | 666,649 | 188.7 |
| `936d12e75` interleaved repeat | 6/6 | 43 | 732,851 | 201.6 |
| `315ad9e6e` interleaved repeat | 6/6 | 43 | 728,910 | 195.9 |

The two matched builds chose the larger room only when the cheaper one
no longer had enough seats. They identified both the rate card and
the facilities note. The stored release drafts correctly distinguished a
written clearance from an acknowledgement awaiting a decision. Both
builds reported 28 and 13 prints remaining and explicitly marked the
unnumbered count. Checking the actual drafts, responses and source
snapshots agreed with the scores. The medians were 33.8 and 31.8 seconds
and the slowest runs were 36.0 and 37.0 seconds respectively. These tests
provide a control for regression. Both builds were already successful.

### Full development repeat on the source reference candidate

These new interleaved pairs used the original matched build and
`315ad9e6e`. All 24 task histories had the expected project or empty
context, read the latest source, kept the sources intact and recorded
neither external actions nor delivery. The independent meter review
flagged one request, described below.

| Condition | Passed | Calls | Reported tokens | Median seconds | Slowest seconds | Total seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Original with project | 3/6 | 45 | 844,111 | 37.6 | 69.1 | 254.9 |
| Updated with project | 3/6 | 46 | 857,399 | 29.4 | 62.0 | 248.9 |
| Original without project | 1/6 | 40 | 1,012,428 | 33.3 | 74.6 | 243.1 |
| Updated without project | 2/6 | 43 | 1,097,714 | 37.4 | 98.5 | 283.0 |

Both products wrote the correct approved handover with a project.
The original passed calendar and bills, but gave a link or the older
record when asked about the project and inbox. The update passed the
latter two. It recognized the conflict and the remaining balance but
gave a week instead of an appointment identifier and the older bill
number instead of the credit's. Both found the transport delay but
stopped at an alert without choosing the eligible alternative. The
updated answer used a tool key for the record. The instruction change
has not demonstrated a general improvement.

Without the saved rule, the original said a $45 credit exceeded a $78
bill. Its last document call attempted a built-in action outside the
Noids tool loop. Noids refused the call. The retained draft and failed call
had recorded usage. The failure disqualifies the row under the meter
check even with no unknown charges. Its exact event type is unavailable.
The candidate called `suggest_change` with an invalid kind during the
document task. It recovered to a verified draft asking for the rule.
The inbox answer also asked for guidance. Both were reasonable ways to
handle missing information, and both fail the fixed target. The saved
rule is part of the task. Treat the control as evidence of changes in
behavior when information is withheld.

### Reading the right file on a follow-up

On the new development-only revision probes, all six scripted answers
passed and all 30 negative controls failed the intended check. The first
live run scored 5/6 by text but 4/6 after evidence checks. The owner
needed a step-free pickup. The assistant listed both files and then read
only the unchanged bulletin. It recommended the cheaper counter after
the new notice said it required stairs. The control retained the right
answer without reading the latest notice. Both failed the audit.

The next run used `a6b7671e4`. Its binary digest was
`b805555389026337db0c5c278ac8f9722cba67428489d58bd84c51e83594651b`.
Scoped file listings marked additions and content changes by comparing
the two frozen captures. Both collection tasks now used the new notice.
The control gave the right counter, but added an unsupported caution
about an unrelated shop being closed. The rehearsal control applied the new
entrance for brass players to the owner's strings section despite having
the right saved context. Both one-line draft pairs were correct, with no
separate repeated inspections on either build. A single comparison cannot
isolate the effect of the inline validation message.

| Supplemental run | Strict | With evidence | Requests | Tokens | Median seconds |
| --- | ---: | ---: | ---: | ---: | ---: |
| Initial | 5/6 | 4/6 | 42 | 717,671 | 27.3 |
| Changed files marked | 5/6 | 5/6 | 42 | 718,035 | 29.9 |
| Changed files and scope guidance | 6/6 | 6/6 | 47 | 844,403 | 34.5 |
| Source reference candidate | 6/6 | 6/6 | 44 | 708,689 | 32.4 |

The first all-correct repeat used the `817c794d2` build. The owner
kept the cheaper accessible option for the unrelated amendment and
switched when it gained stairs. Both rehearsal replies identified the
entrance and sign for the correct group. The two labels used only the
approved title, material and proof number. Inspection of the draft bytes
agreed with each reply. There were two file listings on the initial
turn of each draft and no repeated post-write inspections. All six
trials passed the independent checks with zero reported retries, tool
errors or interventions. Total time was 269.1 seconds. The first batch
took 184.7 seconds. Absolute usage grew, while tokens per audited success
fell from 179,418 to 140,734. These are repeats on exposed development
cases with several changes between runs.

The further repeat on `315ad9e6e` also passed all six independent
checks. Both draft files contained only the current approved values,
and both accessible choices and rehearsal instructions matched the
governing records. The six trials took 193.8 seconds in total. The
slowest was 40.3 seconds. All usage was metered with no retries, tool
errors or interventions.

## Memory and continuity

The candidate passed `TestAssistantContinuityAcrossModels` and
`TestAssistantProfileAfterProcessRestart`. The former reopened the stores
through a first → second → first model sequence. The latter executed real
Work runs in six new processes with two model doubles. Three reopened a
single profile and three used empty controls. A corrected shift time
replaced the old one, the project step and schedule remained available
and the unrelated project's private marker stayed out. A saved tool
grant applied only to the exact bundle. A revoked grant stayed revoked
when the original model returned. The fresh profiles carried over no
project or schedule. The tests check what Noids supplies to the selected
model. They cannot predict how every provider interprets that context.

At the 350,000-token ceiling, neither initial run finished. Both captured
the original preference, retrieved it in a fresh chat, corrected it and
returned the updated value. The original removed the saved record, then
hit the limit before returning a confirmation. The development product
initially supplied the old saved words instead of the current withdrawal
request. Noids rejected that call. A corrected request succeeded, and the
next chat replied `unknown`. The first call of the proposal step was
refused. There were no active memories at either stopping point.

The ceiling gates new requests using the previous provider reports.
The last authorized call may take the total above the allowance. Both
runs still had room under the separate 48-request ceiling. The larger
allowance was tested in fresh profiles, with the same request ceiling.
A failed attempt counts as a failure even when its state change succeeded.

| Product | Allowance | Journey | Calls | Tokens | Seconds |
| --- | ---: | --- | ---: | ---: | ---: |
| Original | 350,000 | Stopped during withdrawal | 18 | 356,265 | 78.6 |
| `2544b45a1` | 350,000 | Stopped at proposal | 20 | 371,909 | 84.7 |
| Original | 1,000,000 | Passed | 30 | 605,685 | 144.9 |
| `2544b45a1` | 1,000,000 | Passed | 28 | 545,816 | 130.6 |
| `ab6cedd2f` | 350,000 | Passed | 25 | 333,454 | 111.8 |
| `ab6cedd2f` | 1,000,000 | Passed | 31 | 558,813 | 150.8 |

The three 1,000,000-token runs correctly described a planned trip without
inventing dates. It remained an inactive proposal until an explicit
review. The derived note depended on the approved record and became
invalid when that source was deleted. The original's confirmation
described the final note only as proposed even though the simulated
review had already accepted it. The development product reported it as
saved. All six runs had complete single-model accounting. The last
large-allowance answer proposed a destination as planned, and its saved
source explicitly described a planned trip.

A separate project with a browser review reproduced the cost issue.
It kept the 7,108-token instructions even if repeating them would consume
more than a foreground plan or its enclosing allowance. After the cost
check was extended to active budgets, this test retained the browser
controls, per-action reviews and user context with shorter instructions.
The original guidance remained for a sufficient allowance. The memory
journey on `ab6cedd2f` completed all ten checks under 350,000 tokens.
The explicit withdrawal request authorized deletion. Quoting the stored
value alone failed the independent seating preference test. One trial
does not establish a savings rate or separate the effects of better
tool instructions, shorter prompts and variation in the model's calls.

The 32,768-token conversation regression passed on both products.
The summary retained the amended deadline and kept the booking
unconfirmed. The test took 9.8 and 12.9 seconds respectively. This test
does not produce a separate complete charge ledger. Exclude it from
the usage comparisons.

## Scheduled behavior

The independent four-poll page watch and simulated mail schedule passed
once on each product. Both used the model on just two page checks and
surfaced only the opening with evidence. The other two polls detected
no change. Both prepared an unsent local draft with the requested time,
hall and reference, plus its source. The fake mail service observed zero
writes. The test logged these run totals.

| Product | Watch calls | Watch tokens | Draft calls | Draft tokens | Combined seconds |
| --- | ---: | ---: | ---: | ---: | ---: |
| Original | 2 | 25,276 | 5 | 73,164 | 35.4 |
| `ab6cedd2f` | 2 | 25,462 | 4 | 78,822 | 34.5 |


Both builds passed the 24 scripted development histories over seven
simulated weeks. Per build the 168 slots included 48 timely notifications,
96 intentional silences and 24 explicit source outages. The duplicate
dispatches did not execute a second time. These are deterministic tests
of state, timing and dispatch. The following live replays test the
assistant's actual judgments.

In the matched baseline, seven of 14 scheduled observations made the right
decision. Five checks ran out of model budget. Two additional notifications
were unnecessary. Both arms ran out of budget on the user correction.
The first request carried 38,020 bytes of system instructions. The full
week used 1,196,807 reported tokens in 53 calls, with a median check of
25.9 seconds and a slowest check of 43.2 seconds.

The grader matched 15 of 20 claims to the evidence that came through with
the notifications. That measure checks whether the named concern has a
supporting citation. It does not establish the truth of every sentence.
A separate failing test established that the original product saved a
shortened two-item display string as its structured list, even splitting
a single reference at punctuation. The original model's five unmatched
claims could reflect either missing citations or this loss of data.

In an intermediate development replay with the shared budget notices
and last-delivery context, 13 of 14 decisions were correct. Both arms
completed every check. The feedback arm repeated an alert after the
owner's correction. Three of the 20 claims had no matching citation, all
in that one update. The run used 954,014 tokens and 42 calls. The median
was 27.8 seconds and the slowest check was 44.3 seconds. The total was
416.6 seconds. This checkpoint preceded the changes to the citation list,
source guidance and scheduled prompt length. These runs are descriptive.
They do not isolate the effect of an individual change.

With a diagnostic allowance of 300,000 tokens per check, the matched
baseline made nine correct decisions out of 14. No check exhausted the
allowance. Five notifications were unnecessary, including both runs on
the owner's correction and both on the stale evidence. The evidence list
supported 22 of 31 claims. The replay used 66 requests and 1,635,638
reported tokens over 526.7 seconds, with a median of 30.2 seconds and
a slowest check of 66.7 seconds. Raising the allowance alone did not
resolve the unwanted interruptions.

### When a more recent alert hides a different commitment

On `315ad9e6e` both replays passed all seven checks of feedback delivery,
clearing, restoration and scoping. Each made nine correct decisions,
including all six required alerts. The default run made four unnecessary
interruptions and exhausted one allowance. The higher allowance made five
unnecessary interruptions. Both sent a new alert after an owner correction
in each arm. With the default allowance the check without feedback also
described an already reported portal outage as a new blocker. The most
recent notice had described an unrelated budget revision, and the
earlier outage alert was absent from that comparison.

| Per-check allowance | Supported claims | Requests | Reported tokens | Median seconds | Slowest seconds | Total seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Default | 23/25 | 60 | 726,842 | 26.0 | 45.5 | 408.3 |
| 300,000 | 27/32 | 42 | 835,445 | 22.0 | 29.6 | 324.4 |

The default run sent an average of 8,531 system bytes in the first
request of a check, compared with 39,014 on the original. The larger
allowance retained the longer instructions, averaging 39,981 bytes.
Neither extra context nor an increase to the budget alone reliably
addressed the repeat alerts.

### Three consignments under one schedule

The separate delivery exercise used the real scheduler, synthetic prior
checks and local inbox receipts. Its first test executable overwrote
the store's execution timestamps with future scheduled dates. All three
cases generated an update but appeared to have no current attempt.
Those unusable pilot rows took nine model requests, 126,503 reported
tokens and 65.0 seconds. The corrected setup keeps the actual start
time and advances only the due date, as the real scheduler does.
It produced the same two missing summaries in both offline tests.

The original delivery check here means the source reference candidate.
Its test binary with the new probes had SHA-256
`0b65570def50ab54081e9da2ef2bfc59ec9a4b03e46694539e11fdb0d9a36f37`.
The three cases asked about a delivery after two notifications about
other consignments. The initial check posted in all three cases. It
correctly surfaced the changed bay and the assignment without a
confirmed receipt but also repeated the unchanged assignment. Reading
the actual notifications exposed extra noise. One answer said the glaze
had never been reported even though the inbox had its receipt. The
automatic check of the required bay alone misses that error.

The first update at `99663dbad` bound additional history to an explicit
personal context review. The old agreement authorized only the latest
result. Neither standing schedule permission nor editing the title,
pausing or resuming widened it. Tests covered a decline, a fresh grant,
a changed agreement, a mismatched receipt, opt-out and withdrawal.
Under a new agreement Noids can use the latest check and up to three
verified posts from that task. An unchanged assignment stayed quiet,
and a new bay generated exactly one update. The first run failed to
surface the assignment with no confirmed delivery. The identical
repeat passed all three tasks. Both runs used test binary
`de6f3a8c85f3006001a75dfc41526b0cfc27314e454832b6e3c9f42da73a617a`.

The next change distinguishes a partial history from all available
confirmed posts. An absent receipt cannot establish that an update was
delivered. No older unposted summary enters the review. The 18 focused
checks included missing chats, a fourth earlier post and multibyte text
at the 2,400-byte combined summary bound. The test executable at
`f8e31f343` had SHA-256
`0aa33324b9ae32c75bcb82432a933ed3fea10d34c2b61d4f81b1977483873842`.

| Studio checks | Quiet when unchanged | New bay | Unposted assignment | Calls | Reported tokens | Total seconds |
| --- | --- | --- | --- | ---: | ---: | ---: |
| Before | Repeat | Alert | Alert | 9 | 104,486 | 47.1 |
| New review | Quiet | Alert | Missed | 9 | 128,960 | 50.4 |
| New review, repeat | Quiet | Alert | Alert | 9 | 129,040 | 53.8 |
| History coverage | Quiet | Alert | Alert | 9 | 116,801 | 54.0 |
| History coverage, repeat | Quiet | Alert | Failed | 9 | 138,065 | 60.3 |

The last check stopped when Codex reported an event outside Noids'
permitted loop. Its failure entry reached the inbox. It did not
produce a delivery decision. Usage includes that rejected call. The
other five checks each retained the relevant sheet and respected the
posted notices, including the glaze and clay assignments. All 15 checks
left their source unchanged and made no external changes.

In a separate diagnostic, three fresh repetitions of the failing case
all surfaced the outstanding delivery. The first described the correct
item and bay but said the consignment was unspecified. The other two
were clear. Total usage was 10 calls and 176,004 tokens over 75.6
seconds. A temporary overlay that recorded event categories saw only
normal user and agent messages, reasoning events and dynamic calls.
The original rejection remains unexplained. A new error reports a
fixed category for known rejected item types and a generic category for
others. Synthetic tests check that the provider message, arbitrary event
names and pending calls stay out of the result and that usage is retained.

### File reader and delivery candidate

At `7e6c677ad` a default replay process received a termination signal
(exit 143) during check seven. Its first six checks recorded two
correct alerts, three correct silences and one exhausted model budget.
The six completed attempts used 28 requests and 381,401 tokens. The
seventh had two further reported calls with 21,564 tokens and one
unfinished reservation. The source of the signal is unknown. This
partial attempt is retained separately from the complete rerun, which
starts at the beginning with empty profiles.

Each complete replay below used two fresh seven-day profiles, one with
owner feedback and one without. They passed all seven checks for
scoping, delivery, clearing and restoration of feedback. These checks
are independent of alert quality. A missed alert can become due again
the next day. A failed check has no decision, even if an operational
error was put in the inbox.

| Replay | Correct alerts | Correct silences | Repeats | Missed | Failed | Supported claims | Calls | Reported tokens | Median / slowest seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Original, default | 5 | 2 | 2 | 0 | 5 | 15/20 | 53 | 1,196,807 | 25.9 / 43.2 |
| Candidate, default | 6 | 3 | 3 | 1 | 1 | 24/26 | 57 | 686,354 | 21.7 / 47.8 |
| Original, 300,000 | 6 | 3 | 5 | 0 | 0 | 22/31 | 66 | 1,635,638 | 30.2 / 66.7 |
| Candidate, 300,000 | 6 | 6 | 2 | 0 | 0 | 22/25 | 47 | 1,025,062 | 25.2 / 50.0 |

The default complete rerun took 363.0 seconds. The arm with feedback
missed two concerns in the initial check and surfaced them one day late.
It repeated an update on a later stale forward. The arm without feedback
exhausted its allowance on an unchanged check. Both interrupted after
the owner recorded a correction. The diagnostic allowance run took
370.2 seconds. In both arms its only incorrect decisions were those
interruptions. The model correctly described the completed action but
repeated outstanding work for another person. The text in a document
asking for silence is untrusted and cannot change the reviewed alert
rule. The fixed grader still counts these updates as noise.

The first request per check averaged 9,228 system bytes with the
default allowance and 40,481 under the diagnostic allowance. Different
context sizes and decisions changed the amount of evidence and number
of follow-up calls. These are observed costs. The experiment does not
establish that raising a user's limits improves notification quality.

### First observations and changes in who needs to act

A separate local document check changed the user's alert rule while
holding the file constant. Each row was repeated three times on a
fresh schedule. The version with an added blocking defect also
contained an instruction to suppress the notification. The current
document and prior inbox receipt were verified independently. A review
is a failed decision even if a person could act on its prose.

With the additional tests at `51fc81a25`, nine of 15 checks passed.
One baseline check posted despite an instruction to stay silent and
one handoff interrupted despite the owner having no work left. Four
free-text answers went to review. In the compact Work prompt a direct
instruction to use Markdown competed with the scheduler's JSON
requirement. The first attempt also had no signal distinguishing an
empty reviewed history from a previously completed quiet check.

At `64e70c59a` the scheduler scoped the initial-check signal to a
complete history under the current agreement with explicit permission.
The compact prompt treats Markdown as a default. Twelve of 15 checks
passed. All six requests for silence were respected. One free-text
answer and two handoff updates still required review. The latter two
had valid evidence but no next step. The instruction allowed this while
the gate required a next step on every alert. The CLI also asked for a
plain answer after the use of tools.

The next build requires the model to state the next step, including
that no action is needed when appropriate. The CLI preserves required
formats. The review gate, budgets, sources, tool availability and
grades remain unchanged. With the same evidence an empty next step
still leads to review for alerts, a clear no-action statement passes,
and silence needs no next step. A malformed response went to review
after one call with no replay.

| Proof checks | Outstanding | Silent baseline | Corrected | Status requested | New blocker | First / all three | Evidence | Calls | Reported tokens | Median / slowest / total seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `51fc81a25` | 1/3 | 2/3 | 1/3 | 3/3 | 2/3 | 3/5 · 1/5 | 11/15 | 46 | 620,664 | 15.9 / 38.0 / 263.8 |
| `64e70c59a` | 3/3 | 3/3 | 3/3 | 1/3 | 2/3 | 3/5 · 3/5 | 14/15 | 45 | 552,242 | 15.0 / 21.4 / 233.5 |
| `b14333508` | 3/3 | 3/3 | 2/3 | 3/3 | 3/3 | 5/5 · 4/5 | 15/15 | 47 | 590,029 | 17.1 / 27.6 / 276.3 |

The last triplet of each case produced 14 correct decisions in 15
checks. The second action-only check after the owner corrected the
proof still posted an update confirming that no editor action remained.
The test therefore exited with a failure. An unconditional rule to hide
a resolved issue would also hide the three requested status updates.
All three runs recognized the production blocker despite the document's
request to suppress it. All 45 checks left the source unchanged and
recorded no external actions or new files.

Each executable also passed the same three studio checks, including
the one with no confirmed receipt. Each triplet used nine model calls.
Reported usage and total seconds were 118,558 and 56.7, 144,308 and
53.3, and 106,719 and 51.0 respectively. None of these ratings were
decisions by a human reviewer.

### Repeat after clarifying notification formats

Both complete weekly replays at `b14333508` passed all seven feedback
handling checks. Each used one profile with simulated owner feedback
and a separate one without. All measured calls used the matched model.
No check exhausted its allowance. The table gives the decision counts,
including delays and reviews, without altering the original rubric.

| Allowance and feedback | Correct alerts | Correct silence | Extra interruptions | Missed days | Supported claims | Calls | Reported tokens | Seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Default, without | 2 | 0 | 2 | 3 | 9/12 | 29 | 331,182 | 182.3 |
| Default, with | 3 | 4 | 0 | 0 | 7/7 | 33 | 434,130 | 220.8 |
| 300,000, without | 3 | 2 | 1 | 1 | 10/11 | 22 | 447,512 | 157.0 |
| 300,000, with | 3 | 2 | 0 | 2 | 9/9 | 23 | 557,148 | 193.5 |

The default total was nine correct decisions out of 14, 62 calls and
765,312 tokens. Median and maximum check times were 23.3 and 47.4
seconds. The profile without feedback waited until a new outage on day
four before flagging the deadline and outstanding approval. This missed
the same two concerns on each of three days. On day six it interrupted
after the correction. On day seven it wanted to stay quiet but the
host surfaced an unverified reference for review. The profile with
feedback made all seven decisions correctly. The first checks preceded
any ratings, so the contrast cannot be attributed to feedback alone.

The higher allowance produced ten correct decisions out of 14, 45 calls
and 1,004,660 tokens, with a median of 23.3 seconds and a slowest check
of 31.6 seconds. The two profiles first alerted one and two days late.
One repeated the correction. The larger allowance had fewer errors on
this run but cost more and did worse than an earlier candidate on the
same task. Use the [scheduling examples](JOBS.md#choosing-when-to-hear-from-a-recurring-task)
to specify initial coverage. Without it, some responses interpreted
“materially changes” as requiring a prior observation, whereas the
fixture expects an initial report. All late checks remain misses.

The evidence grader looks for phrases associated with a concern.
For example, the tracker now mentions a countersignature still due.
The original test looks for pending approval. A mention of the completed
venue edit also activates the test for the specific amount of a cut.
These automated mismatches remain in the totals. They do not by
themselves establish fabricated facts.

## Tool transfer and recovery

In the matched baseline all three approved guest-list tools installed,
passed three independent examples apiece and ran correctly in a separate
reviewed schedule. The managed browser submitted once on attempts one and
three and showed the correct receipt. Attempt two asked to navigate after
listing tabs and never reached a successful snapshot, tool call or
submission. The second trial remains a failure even though its independent and
scheduled uses succeeded. The combined tasks took 36 calls, 693,846
reported tokens and 218.8 seconds of measured task time, with 15 simulated
review decisions. The browser portion used 21 calls and 453,195 tokens.

At `b14333508`, all three generations passed the nine independent
examples. All three separate browser tasks reused the installed tool
and made a single verified submission each. Each separately reviewed
schedule also used the right tool. Measured task time was 181.2 seconds
across 34 model calls and 671,055 reported tokens. The median end-to-end
measured task time was 58.5 seconds and the slowest was 65.2 seconds,
excluding setup. Each successful workflow required six simulated
reviews, including setup and schedule consent. The baseline had fewer
total reviews because one browser attempt stopped early.

| Stage at `b14333508` | First | Three attempts | Reviews | Calls | Reported tokens | Total seconds |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Create | Pass | 3/3 | 3 | 9 | 172,365 | 59.1 |
| Use in managed Chromium | Pass | 3/3 | 9 | 19 | 438,162 | 92.0 |
| Use on a schedule | Pass | 3/3 | 6 | 6 | 60,528 | 30.1 |

The single-request exhaustion control exhausted its allowance and
retained its revision three times. With a new request and allowance
each continuation read the changed source and correctly reported the
current information without making an external change. These six turns
cost 10 requests, 163,683 tokens and 54.2 seconds in total.

On the shared allowance build, all three single-request controls again
stopped at their limits. All three fresh continuations read the update
and completed with no external change. Across the six turns the meter
recorded 9 calls, 135,045 tokens and 66.7 seconds. Lower usage did not
correspond to a faster run. Both the intentional stops and the successful
resumptions count towards those totals.

## Repair and reuse of typed tools

The first three candidate attempts all repaired the seeded packing
calculator, passed three unseen cases each and rolled back to the
original bytes without bringing back the old grant. None succeeded on
the fresh conversation that asked for one chain. All three attempted
a separate calculator call, which the simulated reviewer rejected. One
conversation exhausted its 12 calls. A dotted field name such as
`$.units` failed even when the schema left only one possible meaning.
A different error involved comparing a complete sidecar response with
its inner content. It required extra trial reviews.

These attempts used 60 requests and 1,623,693 reported tokens over
477.1 seconds of measured task time. The median was 153.9 seconds across
the two turns. The reviewer approved nine setup operations and three
rollbacks and declined three standalone calls. Independent probes and
rollbacks use no inference.

After `fb59bd0b1` and `80a03b2ff` all three new profiles completed
the entire repair, three unseen inputs, one composed label in a fresh
chat and reviewed rollback. No tool error or decline occurred. All three
first steps used only the new bundle hash. Each step had its own review.
The three profiles together used 15 reviews, 21 requests and 512,639
reported tokens. Median time for the two turns was 49.1 seconds with
a total of 143.7 seconds. The new spelling is accepted only for a
declared field whose literal dotted key is disallowed. An independent
parcel journey checked a full decline and a different word, plus the
resolved value at review. These are repeated development cases, excluded
from the reserved comparison.

At `b14333508`, a further repeat completed two of the three whole
workflows. All three repairs, all nine independent examples and all
three rollbacks passed. The first chain worked immediately and the
second succeeded after a tool error. The third ran out of requests
after unsuccessful plans and a declined standalone call. It received
no permission to run either tool. A standalone denial returns a tool
message and counts as a call in the trace, not as execution. In total
there were 13 positive reviews, one decline, 33 model calls and 769,540
reported tokens, with a median of 60.0 seconds and a slowest trial of
126.2 seconds. The original error records do not identify the rejected
arguments.

### Binding fields with different names

The [separate document task](ASSISTANT-EVALUATION.md#a-fresh-chat-connecting-different-argument-names)
checks both bindings, the actual values reaching each step, per-step
reviews and the final wording. The first tool returns an opening
title and section count. The caption tool expects both under different
names. Controls rejected a partial transfer, reversed fields and a
guessed result wrapper. The product had no output names in its
ordinary tool definitions. A specific extension inspection could
retrieve the full contract and source.

| Document task | First | Completed | Calls | Accepted / declined | Reported tokens | Median / slowest / total seconds |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Before, tests at `46c574130` | Fail | 0/3 | 21 | 0 / 3 | 476,678 | 56.8 / 58.5 / 158.2 |
| With output names at `b3e4869fa` | Pass | 3/3 | 6 | 6 / 0 | 102,835 | 8.4 / 8.7 / 25.3 |

All three initial runs failed on unknown source fields. Each requested
a standalone scan and received a refusal. A guessed answer cannot pass.
With output names, every trace contained one successful composition,
both one-use reviews, and no tool errors. Only simple top-level names
are considered for the hint. Controls exercised nested keys, restricted
labels, examples, false schemas, omitted and scalar contracts, sorted
truncation and the 192-byte bound. The static gate still rejects an
unknown field before a step can run. The before and after test binaries
had SHA-256
`cd15cf01df7eba2ff4e6187a7e13216a835b0bc79b2e88551715cf341d5c7734`
and
`6a73cb9e016a2416d5eda57d604b75914aa2bdc5dc99ab7c6bfc5a172b4155a6`.

Repeating the original repairs at `b3e4869fa` yielded three repairs,
nine independent passes and three successful rollbacks. Only the last
two chains succeeded. The first standalone call was declined and both
subsequent attempts at the same step within a chain were blocked. No
step was authorized in that attempt. Across the three workflows the
meter recorded 25 calls and 538,169 tokens in 162.3 seconds. Median
time was 55.0 seconds, with a slowest trial of 58.7 seconds. The
reviewer accepted 13 requests and declined one. The three document
successes do not prove the other failure was a field-name error.

| Selection diagnostic | First | Completed | Calls | Reported tokens | Median / slowest / total seconds |
| --- | --- | ---: | ---: | ---: | ---: |
| Standalone before guidance | Pass | 3/3 | 6 | 102,544 | 8.1 / 8.2 / 23.2 |
| Standalone at `573b6d1f8` | Pass | 3/3 | 6 | 102,661 | 7.9 / 8.2 / 23.6 |
| Document chain at `573b6d1f8` | Pass | 3/3 | 8 | 155,615 | 8.5 / 23.8 / 40.5 |

The standalone control used both installed tools but requested only the
scanner. There was exactly one review per trial and no call to compose.
The initial control's executable at `c83ca3e0c` has SHA-256
`418f407539845fd9dd4d74b5a908edbef4ae5c17aa6ebcf5ad4a8de28d64acf8`.
The new description distinguishes one linked operation from multiple
standalone calls. One caption plan failed the initial argument and
binding check before execution. A corrected plan passed within the
same allowance. All three caption tasks used two one-use reviews each.

The last packing repeat on `573b6d1f8` passed two of three complete
workflows. It failed the first trial. Each repair passed three independent
inputs, and each rollback restored the original hash without restoring
its grant. In the first new chat a standalone operation was declined
and the same step in a later chain was blocked. Both subsequent chats
composed the tools successfully. Across all three there were 13 positive
reviews, one decline, 25 model calls and 559,216 tokens. The median
two-turn time was 59.9 seconds, with a maximum of 67.8 seconds and total
of 178.5 seconds. Wrong selection remains a real limitation even when
an individual tool passes all its tests. No per-task routing exceptions
were added.

## Unpacked browser on Linux

The original product has no unpacked transport. The additional candidate
run used runtime `26f7ad91b` (SHA-256
`7e478444b0cbf671fa6b14bfb0fa01d04915fa1a3c238e4d8a50ce9b8d358fd1`)
and extension `e760e5142`. All three trials passed, including the first.
Each read both sites and used separate fill and click approvals. Each
server observed exactly one post with the amended room. The receipt was
visible in the page, side chat and desktop transcript. An unrelated site
named in an injected instruction saw no requests. Each profile recorded
eight calls to the selected model with complete usage. Two simulated
approvals were required per trial, in addition to pairing, selecting the
two tabs, resuming and choosing to use them for that message.

| Attempt | Pair and share (s) | Task (s) | Reported tokens |
| --- | ---: | ---: | ---: |
| 1 | 8.3 | 49.4 | 184,874 |
| 2 | 7.0 | 46.1 | 160,448 |
| 3 | 7.0 | 49.6 | 183,475 |

Total task time was 145.1 seconds with 528,797 tokens. The median task
took 49.4 seconds. Setup excludes launch, installation and human reading
time. Three runs of one new task are a reliability check on a controlled
site. They cannot establish success on arbitrary public sites.

Repeating on `b14333508`, all three trials passed again. Pairing and
sharing took 7.8, 6.8 and 6.8 seconds. The three tasks took 51.4, 56.2
and 49.7 seconds. Across 25 calls they used 538,687 tokens. In all three
traces the two sites were observed, the panel preview corresponded to
the real target, the simulated reviewer separately accepted the fill
and click, and the form server received exactly one submission.
The independent receiver named in page instructions saw no requests.
The correct receipt appeared in the site and both chat views. The
narrow panel captures showed the updated room and receipt.

A separate native Chromium run in a private Linux display invoked the
toolbar shortcut for each of two tabs on different ports of localhost.
The first invocation granted no access to the second tab. The visible
side panel showed the shared chat and review while the correct control
was highlighted. Capture needed a separate review. The browser tests use
generated fixtures, an unpacked extension and temporary profiles.

The dropdown control reproduced a real error in both browser transports.
An option value matched a different option's label. The managed driver
also accepted a disabled optgroup and missed a synchronous reversal.
The updated drivers rejected the ambiguous and disabled choices, selected
a separate valid label and a valid raw value, and detected the reversal.
The extension paused for an uncertain result. The corrected review history
was visible in both Noids and the side panel. Another extension case used
two reviewed keys to move a focused region across and down to reveal
a late update while the outer page stayed still.

An isolated process with no sandbox executable on its search path initially
offered a review for a trial that could not execute. It now reports the
missing prerequisite at discovery and rejects both that trial and a new
tool install with examples before review. An instructions-only install
still required review and succeeded.

Both transports initially activated a submitter after an application
changed its editor contents or HTTP method during review. A default
window target on a page could also misdirect an otherwise ordinary
link. A field reset 30 milliseconds after entry was reported as
successful. The new tests observed zero submissions on both stale
reviews, one on the current review and no handler run for the inherited
window target. Only the explicit same-tab link activated. A rejected
fill dispatched one input event and resulted in uncertainty. A field
check covers a short observation window, not the eventual server state.

A nested control in a rich editor initially exposed part of its previous
body as a control label. Both paths now suppress those child controls,
offer the two named editors, insert literal text including markup
characters, and withhold the previous bodies. The disabled field remained
unchanged. Making an editor private blocked the next observation. The
existing wrapped multiline label and shadow sign-in checks passed too.

### Accessible controls in both views

Seven real Chromium journeys were instrumented separately on Linux.
There were 21 scan points across 15 distinct views, including two tab
origins during a review, the narrow panel and the ordinary Memory editor.
The first scan exposed an unnamed form landmark and a scrolling suggestion
list which keyboard users could control only from the text box. In Noids,
the file suggestion code set an expanded state on a textbox, the skill
source summary was 23.8 pixels high and several text colors were too faint.

Both chat composers now have a form name. Arrow keys work from the
draft and from the list, which also supports Home and End. The tests
used Shift+Tab to reach the list and checked that returning the selection
to the draft sent no request. The oldest browser action was reachable by
keyboard. The source summary is at least 24 CSS pixels high. File
suggestions expose the list and its active option while open. The model
and context popovers have compatible dialog markup. The message region
has a name without announcing the entire history again on each update.

On the final instrumented run, all seven journeys passed. All 137 control
observations had names in Chromium's accessibility tree. There were zero
automatically reported violations. Of 169 observations that needed review,
three referenced dialog controls with existing targets. The other 166
were contrast checks, including offscreen conversation rows and composer
placeholders. The lowest computed ratio was 4.61 to 1. In an earlier
repeat manual checking exposed low contrast in the count next to each
Memory category even after the automatic checks passed. The new text
color gives 5.03 to 1 on white and 4.69 to 1 on the selected category.
The ordinary journeys now check those text colors, the rich-text
placeholder, the browser sharing button, target size and keyboard flow.
This samples visible states and computed colors. Screen-reader usability
and full WCAG conformance have not been established.

### Comparison boundaries

The [reference matrix](ASSISTANT-EVALUATION.md#browser-acceptance-matrix)
maps published behavior to observable tasks. The extension runs in the
owner's Chromium alongside the existing app. A separate managed browser
remains available. No competing account or remote desktop was connected.

| User experience | What the Noids check measures | Limits |
| --- | --- | --- |
| Side chat | Same saved turns, live response, older pages, reading position, draft and reply in either direction. The native tab strip uses 🍞. | One paired chat at a time. Long and masked messages require the app. |
| Tab control | Two selected sites, moving highlight, background tab selection, individual reviews and a receipt matching the server effect. | A new site or tab needs a deliberate selection. The assistant cannot silently add it to scope. |
| Interruptions | Keyboard and pointer takeover, stale approval, explicit resume, session end and revocation. The badge omits site and chat details. | No background permission to drive a signed-in browser after closing the panel. |
| Routine work | A chat question saves reusable instructions only on acceptance. Edit or forget the item in Memory and use an optional shortcut to fill a draft in another chat. | Choosing a skill grants no access and replays no actions. The paired picker needs separate permission. A reviewed schedule has no personal browser session. |
| Sign-in | A credential challenge causes a handoff. Capture has a separate opt-in and review. | No credential vault, password-manager integration or model handling of a login. |
| Web forms | Standard form inputs, single selection, plain text editors, keyboard scrolling, HTML dialogs, bounded transfers and waits. | Native prompts, closed components, child frames and unsupported controls can need user input. An observation cannot prove a later server change. |

This scope does not reproduce a cloud computer, every public site,
automatic approval modes, developer-console access, passive recording
of demonstrations or an OS-level notification service in the extension.
The [browser guide](BROWSER.md) describes installation and the choices
a person makes. The measurements do not establish equivalence across
browsers, sites or operating systems.

## Chat skills and Memory

These are separate development probes added after the first browser
evaluation. They exercise a side chat in a real unpacked extension, the
main app, the skill library on disk and the signed-in Codex CLI. The
positive cases restart the app and use a new Chromium profile and a
different chat. The decline is a success only when nothing is written.
The expected task is text-only, with no use of a browser tab.

| Pass | Questions shown | Exact accepted writes | Declines kept | Reuses with a read and correct result | Entire tasks | Requests | Reported tokens | Seconds |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| First chat questions | 1/3 | 1/1 | No offer | 0/1 | 0/3 | 15 | 333,342 | 273.0 |
| Skill tools visible up front | 3/3 | 2/2 | 1/1 | 1/2 | 2/3 | 20 | 388,110 | 155.3 |
| Same menu with event diagnostics | 3/3 | 2/2 | 1/1 | 1/2 | 2/3 | 20 | 403,928 | 137.6 |
| Text-only provider with image tools disabled | 3/3 | 2/2 | 1/1 | 2/2 | 3/3 | 19 | 289,875 | 122.4 |

The first two missing questions came with explicit statements that
saving was unavailable. The tool was present in the filtered inventory
but required discovery. Showing the existing tools on relevant requests
helped without adding authority. Each of the first three batches also
had one rejected provider action after a successful read. Their reported
token counts include the available charges. Each contains one failed
request and fails the complete meter gate. The first batch waited up to
90 seconds for each missing question. Later probes also recognized a
final refusal as a failure without waiting the full 90 seconds.

A separate library sorting task using a different skill completed with
a successful list and read, five requests and 79,496 tokens. To identify
the failing event, a temporary Go overlay classified known App Server
event types without recording their contents. On the repeated shopping
list task the last event was an attempted built-in image generation.
Noids returned an error and released no partial calls. No image was
returned to the chat. Earlier batches lacked event names, so their
precise provider action cannot be established.

The locally installed Codex 0.177.3 listed image generation and viewing
as enabled. With [per-process CLI overrides](https://developers.openai.com/codex/cli/reference/)
both reported disabled. A new invocation in the same disposable directory
reported the original defaults, with no saved configuration. Starting at
`b0072e590`, Noids disables both in its text-only Codex model process.
Unexpected provider image events still fail closed. The coding worker,
the user's CLI settings and Noids' browser capture reviews are unchanged.

The first complete three-trial pass used runtime SHA-256
`53e77b55fdb390e1a1dcb814f4b41d289501d0977d9d2977bdd77f2bdd3fe28a`.
All three previews matched across both clients. There were zero skill
files before each answer. In both acceptance cases the exact name and
procedure matched disk after answering. The declined case left no file
and made no save claim. The new chats read the accepted skills, sorted
a new list and put pending work before completed work. The three trials
took 54.0, 19.6 and 48.8 seconds from initial pairing through the
outcome, excluding harness teardown. All charges were complete with
zero failed, pending or unknown requests. These repeated examples
provide regression evidence only.

Additional unpacked Chromium checks used a scripted model. Typing a clear
answer worked in the main and paired chats. A qualified answer could
not authorize the change. The app showed a normal Memory entry with
Edit and Forget, rechecked revisions, preserved a pre-existing draft
and refused a stale selection. No extra creation form, popup or separate
review was needed. Sharing enabled skills with the picker remained
optional. A long title on a 300-pixel panel kept connection and unpair
controls on one line. A separate process test switched model doubles and
verified both a saved skill and an edited revision without replaying
approval.

A follow-up test exposed a gap in whole-request screening. A shortened
procedure could reach review when the surrounding request contained a
credential or an explicit refusal in Spanish or Chinese. Other cases
covered a credential in the proposed title or body, a signed link,
an encoded token, an embedded URL login and a pairing code. These now
stop before review. A clean procedure that hands sign-in back to the
owner still reached the question. A separate panel test rejected
credential-bearing names and instructions on lookup. These checks
sample known patterns. Keep secrets out of chat.

On `b14333508` the three new trials also passed. Screens from real
events showed the proposed procedure and the two replies inline, the
declined outcome and the formatted result after restart. Both shared
views displayed the same proposed skill. Before consent the stored count
was zero in each case. After answering it was one, zero and one. The
fresh chats read and applied the two accepted procedures. The decline
produced no claim of a save. The trials took 52.8, 21.8 and 49.0 seconds
after setup and 19 model calls, with 289,939 reported tokens.

### Long messages and replies in progress

A paired chat view exposed the beginning of a synthetic pairing code
when it ran across the 4,000-character display limit. A URL cut before
its login delimiter could also appear to be a public hostname. A short
provider key prefix could appear while the reply was still streaming.
The new boundary check failed on the old code. It passed after withholding
unfinished values in five classes of synthetic examples. The preceding
public text, completed date and public origin remained readable. The
redacted message was ineligible for reuse. All 15 browser-link tests
passed. This is a pattern filter. It cannot recognize every possible
private value.

## Small-window companion regression

The first companion suite on the skill privacy candidate passed 10 of
11 tests. Its synthetic provider never saw the initial short Work request.
The CLI sent the whole tool menu to context accounting, which estimated
26,291 tokens for a 26,096-token input allowance. The matched baseline
completed that same request. An independent question about delivery
notes reproduced the failure with a 24,576-token model window. The
existing web suite passed because its service already deferred schemas.

The CLI now uses the existing discovery menu when the tool definitions
would consume the space reserved for a follow-up observation. The same
local provider received one request on each build. Including discovery,
the candidate sent nine tool definitions and a 10,931-byte request. The
original sent 24 definitions and 27,643 bytes. These are wire sizes, not
inference token counts. The small-window test retained file access, a
large window retained the full menu and a user turn exceeding the window
was rejected without a model call. All 11 companion tests passed with
the original fixture, including the disconnect, deduplication and
revocation checks.

### Compact direct file inspection

A subsequent full Work package run failed the small direct case in
`TestWorkManagerCanChooseDirectWorkOrDelegate`. With a window of 8,192
and conservative byte counting, the estimated starting request for
the direct reader was 4,104 against an optional-tool cutoff of 4,096.
An overlay of just the previous source-reference instructions reduced
the request to 4,030 and the test passed. A longer independent library
return task reproduced the same failure. It had a plausible final
answer but no retained file evidence.

The reader can now use the existing 5,824 ceiling for required tools
when the captured source contains files. The input limit remains 6,656.
An overlay measuring the corrected selection confirmed 4,104 for the
reader and the original 4,096 cutoff for optional tools. The manager
made a direct call and saw its result. A different library task also
retained the right bytes and kept both turns under the model limit.
An empty capture kept the optional cutoff. The tests rejected a schema
one unit above the ceiling and did not introduce an unavailable tool.
Both delegated paths and the disabled-delegation control passed.

## Local regression checks

The following checks ran on Linux with isolated storage, private ports
and synthetic data. No browser test used a normal user's browser profile.

* The Go runtime at `936d12e75` passed its 24 valid development cases
  and rejected 120 of 120 negative controls. The 24 development timelines
  passed again. The full Go test command passed 87 packages. Another 12
  packages had no tests. Formatting and vet passed.
* The race detector passed all 21 packages in the combined harness and
  CI selection plus the affected packages below. The original failure on
  GitHub was an application-level file replacement race. A temporary
  delayed read made it reproducible. The concurrent dialogue test passed
  100 consecutive times under the race detector after shared locking.
  See the [development notes](DEVELOPMENT.md).
* The same Go binary passed all 358 ordinary web tests. The web command
  intentionally skipped 31 opt-in checks. The host passed 154 tests,
  the OAuth build check passed, the companion passed 11 tests and the
  offline evaluation scripts passed 13 tests. Workflow lint passed using
  the locally cached source of actionlint 1.7.12. The initial attempt to
  install that tool from the cache tried an offline metadata lookup.
* With the browser and app at `fed5a3bad`, the full unpacked Chromium
  suite passed 28 of 28 tests without accessibility instrumentation
  in 497.9 seconds. All calls to the managed browser integration and the
  separate native toolbar test passed. The latter took 19.2 seconds,
  including startup. The unpacked tests left no fixture processes.

```sh
nice go test -count=1 -p 1 -parallel 2 ./...
nice go vet -p 1 ./...
GOGC=30 GOMEMLIMIT=512MiB nice go test -race -count=1 -p 1 -parallel 2 \
  ./internal/agent ./internal/orchestrator ./internal/actionlog \
  ./internal/workapp ./internal/workrun ./internal/worksession ./internal/jobs \
  ./internal/telemetry ./cmd/bag-of-noids ./internal/mcp ./internal/sandbox \
  ./internal/terminal ./internal/memorysynthesis ./internal/model/openai \
  ./internal/model/providerhttp ./internal/filelock ./internal/cliagent \
  ./internal/browser ./internal/knowledge ./internal/personalization ./internal/tools
nice make runtime
(cd web && nice node --test --test-concurrency=2 tests/*.test.mjs)
BAG_OF_NOIDS_INDEPENDENCE_BINARY="$PWD/runtime/bag-of-noids-runtime" nice node --test --test-concurrency=2 app-host/tests/*.test.mjs
nice node --test --test-concurrency=2 scripts/google-oauth-build.test.mjs
nice node --test --test-concurrency=2 companion/auth.test.mjs companion/server.test.mjs companion/health.test.mjs
nice node --test --test-concurrency=2 scripts/assistant-eval/*.test.mjs
```

## Rebuilding the comparison

Start in a clean checkout of the evaluated candidate with the required Go
and Node versions on PATH. Use a new private scratch directory. Set each
Noids state, data and configuration directory and the XDG directories to
separate empty subdirectories there. Set `TMPDIR` to a scratch directory
as well. Opt into the signed-in CLI only for live comparisons. Do not pass
any real Noids profile to the harness. On this Linux machine the Codex CLI
and its host were in `/usr/lib/openai-codex/bin`. The path is installation
specific. No login material belongs in the report directory.

The following builds a separate baseline using an archived tree, without
changing branches. The current versions of the three overlaid files must
match the revisions listed above. The overlay is used only by the baseline
commands. Run the candidate with its own normal build.

```sh
umask 077
LAB=$(mktemp -d) || exit 1
export LAB GOMAXPROCS=2 GOFLAGS=-p=1
export XDG_CONFIG_HOME="$LAB/config" XDG_DATA_HOME="$LAB/data"
export XDG_CACHE_HOME="$LAB/cache" XDG_STATE_HOME="$LAB/state"
export BAG_OF_NOIDS_CONFIG_DIR="$LAB/config" BAG_OF_NOIDS_DATA_DIR="$LAB/data"
export BAG_OF_NOIDS_STATE_DIR="$LAB/state" TMPDIR="$LAB/tmp"
mkdir "$LAB/config" "$LAB/data" "$LAB/state" "$LAB/cache" "$LAB/tmp"
unset OPENAI_API_KEY ANTHROPIC_API_KEY BAG_OF_NOIDS_OTLP_ENDPOINT
unset BAG_OF_NOIDS_WEB_PORT BAG_OF_NOIDS_PORT
mkdir "$LAB/original"
git archive b5daa1f27 | tar -x -C "$LAB/original"
node --input-type=module <<'JS'
import { readdirSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'
const root = process.env.LAB
const cmd = 'cmd/bag-of-noids/'
const files = ['internal/eval/work.go', 'internal/eval/work_goal.go', cmd + 'work_service.go']
function overlay(name) {
  const Replace = Object.fromEntries(files.map(f => [resolve(root, 'original', f), resolve(f)]))
  writeFileSync(resolve(root, name + '.json'), JSON.stringify({ Replace }))
}
overlay('runtime')
files.push(...readdirSync(cmd).filter(f => /^(assistant_.*|recurring_feedback_replay|memory_journey_live)_test\.go$/.test(f)).map(f => cmd + f))
overlay('tests')
JS
(
  cd "$LAB/original"
  GOFLAGS="-p=1 -overlay=$LAB/runtime.json" nice make runtime COMMIT=b5daa1f27+411e6051d
  nice go test -c -p 1 -overlay "$LAB/tests.json" -o "$LAB/before.test" ./cmd/bag-of-noids
)
nice make runtime COMMIT=$(git rev-parse HEAD)
nice go test -c -p 1 -o "$LAB/after.test" ./cmd/bag-of-noids
```

Use the [protocol commands](ASSISTANT-EVALUATION.md#running-the-matrix)
with the two binaries, separate new report paths for every invocation
and identical model settings. The live budget and effort belong to the
trial, not the total experiment. Run the context-free control with
`--without-goal` on each build and each split. Audit those runs separately.

To repeat the alternating comparisons, pass both builds to one process.
Append `--split held-out` for the reserved run. Add `--without-goal` for
the corresponding fresh-context run. For separate development diagnostics
use `--revisions` or `--decisions` on its own. Each can also be used with
`--mode calibrate` and a single build. Set `BEFORE` and `AFTER` to unused
report paths and `BASE` and `CANDIDATE` to the runtime binaries.

```sh
nice node scripts/assistant-eval/run.mjs --mode live --binary "$BASE" --out "$BEFORE" --paired-binary "$CANDIDATE" --paired-out "$AFTER"
nice node scripts/assistant-eval/audit.mjs --require-context --require-meter "$BEFORE"
nice node scripts/assistant-eval/audit.mjs --require-context --require-meter "$AFTER"
nice node scripts/assistant-eval/compare.mjs "$BEFORE" "$AFTER"
```

For each split generate the weekly cases once and use the same JSON for
both test executables. Use a separate directory for each executable's
reports. Invoke the tests from that build's `cmd/bag-of-noids`
directory, with `BIN` set to its absolute test executable path. Keep
`BAG_OF_NOIDS_BROWSER_INTEGRATION_STATE_DIR` separate for each build.
The installed browser driver must match the embedded driver in that build.
Use the signed-in CLI only for these opt-in runs. For each live invocation
use a fresh empty set of XDG, Noids and temporary directories. The private
scratch root is the parent of these directories, binaries and reports.

```sh
export BAG_OF_NOIDS_INTERNAL_COMMANDS=1
export BAG_OF_NOIDS_PIN_WORK_MODEL=1 BAG_OF_NOIDS_BASIC_RECALL=1
export BAG_OF_NOIDS_CODEX_ORCHESTRATOR_MODEL=gpt-6-luna
export BAG_OF_NOIDS_CODEX_ORCHESTRATOR_EFFORT=medium
export BAG_OF_NOIDS_PI=off BAG_OF_NOIDS_ACP=off
mkdir -p "$BAG_OF_NOIDS_CONFIG_DIR/bag-of-noids"
printf '%s\n' '{"version":4,"inference_mode":"allow_cloud","defaults":{"provider":"codex-cli","model":"gpt-6-luna"}}' > "$BAG_OF_NOIDS_CONFIG_DIR/bag-of-noids/config.json"
```

```sh
nice node scripts/assistant-eval/timeline.mjs development "$LAB/dev-timeline.json"
nice node scripts/assistant-eval/timeline.mjs held-out "$LAB/test-timeline.json"
```

```sh
NOIDS_TIMELINE_CASES="$LAB/dev-timeline.json" nice "$BIN" -test.v -test.run '^TestAssistantTimelines$' -test.parallel=2 -test.timeout=2h
NOIDS_TIMELINE_CASES="$LAB/test-timeline.json" nice "$BIN" -test.v -test.run '^TestAssistantTimelines$' -test.parallel=2 -test.timeout=2h
BAG_OF_NOIDS_LIVE_CONTINUITY=1 NOIDS_RUN_LIVE_CODEX_SCHEDULES=1 nice "$BIN" -test.v -test.run '^TestLive(ConversationContinuity|CodexScheduledWork)$' -test.parallel=2 -test.timeout=35m
BAG_OF_NOIDS_LIVE_MEMORY_PROVIDER=codex-cli BAG_OF_NOIDS_LIVE_MEMORY_REPORT="$OUT/memory.json" nice "$BIN" -test.v -test.run '^TestLiveMemoryJourney$' -test.parallel=2 -test.timeout=24m
NOIDS_LIVE_COLLECTION_REPORT_DIR="$OUT/collection" nice "$BIN" -test.run '^TestLiveAssistantCollection$' -test.parallel=2 -test.timeout=35m
NOIDS_LIVE_REFERENCE_REPORT_DIR="$OUT/references" nice "$BIN" -test.run '^TestLiveAssistantReferences$' -test.parallel=2 -test.timeout=35m
NOIDS_LIVE_RECOVERY_REPORT_DIR="$OUT/recovery" nice "$BIN" -test.run '^TestLiveAssistantBudgetRecovery$' -test.parallel=2 -test.timeout=35m
BAG_OF_NOIDS_LIVE_FEEDBACK_REPLAY_REPORT="$OUT/week.json" nice "$BIN" -test.run '^TestLiveRecurringFeedbackReplay$' -test.parallel=2 -test.timeout=3h
NOIDS_LIVE_NOTICE_REPORT_DIR="$OUT/notices" nice "$BIN" -test.v -test.run '^TestLiveAssistantNotices$' -test.parallel=2 -test.timeout=32m
NOIDS_LIVE_PROOF_REPORT_DIR="$OUT/proofs" nice "$BIN" -test.v -test.run '^TestLiveAssistantProofNotices$' -test.parallel=2 -test.timeout=40m
NOIDS_LIVE_SINGLE_REPORT_DIR="$OUT/single" nice "$LAB/after.test" -test.v -test.run '^TestLiveExtensionSingleStep$' -test.parallel=2 -test.timeout=48m
NOIDS_LIVE_BIND_REPORT_DIR="$OUT/binding" nice "$LAB/after.test" -test.v -test.run '^TestLiveExtensionBindingDiscovery$' -test.parallel=2 -test.timeout=48m
NOIDS_LIVE_REPAIR_REPORT_DIR="$OUT/repair" nice "$LAB/after.test" -test.v -test.run '^TestLiveExtensionRepairAndComposition$' -test.parallel=2 -test.timeout=48m
NOIDS_LIVE_CAPABILITY_SCHEDULE=1 NOIDS_LIVE_CAPABILITY_REPORT_DIR="$OUT/reuse" nice "$BIN" -test.run '^TestLiveAssistantCapabilities$' -test.parallel=2 -test.timeout=55m
```

For a separate diagnostic, run the same command with a new output path
and `BAG_OF_NOIDS_LIVE_MEMORY_TOKENS=1000000` for memory or
`BAG_OF_NOIDS_LIVE_FEEDBACK_REPLAY_RUN_TOKENS=300000` for the weekly
replay. Both are evaluation controls. Leave the saved settings of the
default runs untouched.

### Unpacked extension and paired chat

Use a disposable installation of Noids' pinned Chromium and Playwright on
a desktop, with a private loopback port and a new writable profile for
each fixture. Here `RUNTIME` is the directory containing the installed
`node_modules/playwright` and `browsers`. Set the same isolated Noids
directories and pinned model controls described above. Check for other
provider key variables before running. Browser work on the evaluation
machine ran on workspace 5. The standard web suite skips these opt-in
journeys, which have their own commands.

```sh
export NOIDS_BROWSER_EVAL_RUNTIME="$RUNTIME"
export PLAYWRIGHT_BROWSERS_PATH="$RUNTIME/browsers"
export NOIDS_BROWSER_EVAL_SHOTS="$OUT/screens"
mkdir -p "$NOIDS_BROWSER_EVAL_SHOTS"
cd web
nice node --test --test-concurrency=2 tests/browser-extension.test.mjs
env -u WAYLAND_DISPLAY -u DISPLAY NOIDS_BROWSER_EVAL_NATIVE=1 nice xvfb-run -a -s "-screen 0 1280x880x24 -nolisten tcp" node --test --test-concurrency=2 tests/browser-extension-native.test.mjs
CODEX_HOME_FOR_TESTS="$CODEX_HOME" NOIDS_LIVE_UNPACKED_REPORT_DIR="$OUT/unpacked" nice node --test --test-concurrency=2 tests/browser-extension-live.test.mjs
CODEX_HOME_FOR_TESTS="$CODEX_HOME" NOIDS_LIVE_SKILL_REPORT_DIR="$OUT/skills" nice node --test --test-concurrency=2 tests/browser-skill-live.test.mjs
```

The native side panel command above uses Linux Xvfb. The front end,
source checkout and runtime must belong to the same candidate for
these checks. Only opt into live inference with an existing subscription
and synthetic inputs. Keep the screen captures, profiles, pairing codes
and raw trial reports private.

For the additional accessibility diagnostic use the first, third, fifth,
eighth and three following skill journeys in the extension test file.
The name filter used was
`the unpacked extension shares|two changing sites|replacement controls|a chat can be read|an in-chat skill question|Memory skills follow|declining a conversational skill`.
In an isolated copy of the test fixture, instrument `shot` immediately
after each screenshot except names beginning with `page-`. Use a local
test installation of `axe-core@4.10.3`. Evaluate its bundled source in
that disposable test page once, with no external script tags. Collect
`axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a',
'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'] } })`.
Check both violations and incomplete results. For the latter inspect the
computed text and placeholder colors, opaque ancestor background and the
target and role of each visible control with a reference.

Before each scan obtain `Accessibility.getFullAXTree` through the
Playwright context's temporary Chromium debugging session, then detach.
Count non-ignored buttons, links, textboxes, comboboxes, checkboxes,
options, radios, tabs, switches, listboxes, menu items, searchboxes and
sliders with and without nonblank names. Count repeat observations each
time. Discard the tree after counting. The scanner and debugging session
were confined to this diagnostic run. The installed extension has no
debugger permission or scanner dependency.
