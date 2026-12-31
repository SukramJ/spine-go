# Security audit profile

What a security audit of this fork starts from. It is the input of the owner's
`security-audit` method, which several repositories share and which is kept
outside this one. The page describes structure, assumptions and decisions. It
never names an open finding. This repository has no `SECURITY.md`.
Report what concerns the fork privately under *Security* in the fork's own
repository; `CONTRIBUTING.md` names a private contact for upstream's code.

This is a fork of enbility/spine-go, branch `eebus2mqtt`; [FORK.md](../../FORK.md)
lists every change to upstream `v0.8.0`. The profile exists in the fork only.
[ARCHITECTURE.md](../../ARCHITECTURE.md) explains devices, entities and features.

spine-go is a library: the SPINE data model and the handling of devices, entities
and features on top of SHIP. It opens no socket and reads no file. "Entry points"
are the functions that take bytes or values of a remote device, and an "attacker"
is whoever can send them through a consumer. The known consumer of the fork is
go-eebus2mqtt, through the eebus-go fork.

## What is worth protecting

1. **Writes to local server features.** In the consumer they are power limits and
   failsafe values; a wrong, forged or lost write is a physical action.
2. **The assignment of messages, bindings and subscriptions to the right device.**
   It decides who may write and who is notified.
3. **Availability of the consumer process**, above all of the heartbeat and of the
   connections to other devices.
4. **The cached data of remote devices**, on which the consumer acts.

## Attackers

| Attacker | Has | In scope |
| --- | --- | --- |
| Paired remote device that misbehaves or is compromised | any bytes as SPINE datagrams, in any order and number, over its own SHIP connection | yes, the reference attacker |
| Second paired device | the same, and knowledge of the addresses of the first | yes, for what concerns the first |
| Device that is not paired, someone on the network path | nothing that reaches this library | no, that is ship-go |
| The program that uses the library | the whole API | no, but a trap in the interface is a result |

## Entry points

The SHIP connection identifies the sender by its SKI. Device addresses inside a
datagram are the sender's own claim.

| Entry point | Default | Protection | Code |
| --- | --- | --- | --- |
| Datagram bytes from SHIP | on | `encoding/json` into the model; empty objects are turned back into empty lists first | `HandleShipPayloadMessage`, `HandleSpineMesssage`, `fixupSliceFields` in `spine/device_remote.go` |
| Header, command and filters | on | the function has to be named and equal in command and filters when a filter is present | `ProcessCmd` in `spine/device_local.go`, `ValidateFunctionConsistencyStrict` in `model/cmd_validation_additions.go` |
| Detailed discovery, reply and notify | on | device address unique and unchanged per connection; incomplete features ignored; entity 0 stays | `spine/nodemanagement_detaileddiscovery.go`, `AddEntityAndFeatures` in `spine/device_remote.go` |
| Subscription and binding calls | on | one address local, the other of the requesting device; role and type; one binding per local server feature, none on NodeManagement | `checkDevices`, `addressDetails` in `spine/util.go`, `spine/binding_manager.go`, `spine/subscription_manager.go` |
| The same calls before discovery | on, deferred | 32 per device, 10 s | `deferRequest` in `spine/nodemanagement.go` |
| `write` | off per function until `AddFunctionType` allows it | message counter, operation, binding; then the approval callbacks, or stored at once if there are none | `ProcessCmd`; `HandleMessage`, `ApproveOrDenyWrite`, `executeWrite` in `spine/feature_local.go` |
| `reply`, `notify` | on | stored in the cache of the sending device's feature | `processReply`, `processNotify` in `spine/feature_local.go`, `UpdateData` in `spine/feature_remote.go` |
| `read` | on for server and special features | role; the answer carries the whole function data | `processRead` in `spine/feature_local.go` |
| `result` | on | calls the callbacks registered for the referenced counter | `processResult` in `spine/feature_local.go` |
| Partial and delete filters | on | key and `writecheck` tags; protected fields can't be deleted by a remote write | `UpdateList` in `model/update.go`, `Merge` in `model/collection_operations.go`, `UpdateList` in `model/smartenergymanagementps_additions.go` |
| Times, durations, scaled numbers as text | when read; the end of a `TimePeriodType` already while decoding | format lists, range check of durations | `model/commondatatypes_additions.go` |

Incoming datagrams are handled on the goroutine that calls
`HandleShipPayloadMessage`. Other goroutines carry approval and response
callbacks, application event handlers, the timers of approvals and deferred
requests, and the heartbeat. An approved write is stored on the goroutine that
calls `ApproveOrDenyWrite`. The library itself recovers no panic.

## Outbound connections

None of its own. `Sender` in `spine/send.go` hands answers, requests and
notifications to the SHIP writer given to `SetupRemoteDevice`.

## Expected from libraries

| Module | Expectation |
| --- | --- |
| ship-go | data only from a trusted SKI, with the right SKI; message size limited; one message of a connection at a time; a closed connection is reported |
| `encoding/json` | nesting depth limited; no panic on foreign bytes |
| rickb777/period | an unreadable duration is an error, never a panic |
| golanguzb70/lrucache | the notification cache stays at 100 entries |

`go.mod` names upstream's ship-go `v0.7.0`; go-eebus2mqtt replaces it with its
ship-go fork, so the library's own tests and the consumer use different trees.

## Expected by consumers

From the profile of go-eebus2mqtt; an audit here confirms or rejects each.

- A malformed or missing field is an error, never a panic.
- A write reaches the consumer only from the bound device.

## What consumers must do themselves

- Accept only paired devices and limit message size and rate below SPINE.
- Register an approval callback (`AddWriteApprovalCallback`) on every writable
  feature whose values matter, check range and plausibility there, and answer
  within the timeout (10 s, `SetWriteApprovalTimeout`). Every callback has to
  approve. The binding says who may write, not what.
- Expect a write without a filter to replace the stored list as it was sent.
- Treat all remote data as optional and untrusted: nil fields, any number, any
  text. Encode names before showing, logging or publishing them.
- Not rely on the order of events: application handlers and callbacks each run on
  a goroutine of their own, and the consumer handles their panics.
- Treat the results of `DataCopy` as read-only; the copy is shallow.
- Use a `replace` directive to get the fork; the module path is upstream's.

## Checks that already run

| Check | Covers | Does not cover |
| --- | --- | --- |
| `.github/workflows/fork.yml`: build, vet, tests with the race detector | pushes and pull requests to `eebus2mqtt` | the consumer's combination of the three forks |
| `.github/workflows/default.yml`: build, tests with the race detector | pull requests, pushes to `dev` and `main` | pushes to `eebus2mqtt` |
| golangci-lint with gosec, gosec as SARIF, in the same workflow | reports | never fails the build |
| Tests in `spine/` and `model/`, recorded messages in `integration_tests/` | the fork's fixes, update rules, discovery | arbitrary datagrams; there is no fuzz test |
| `spine/msgcounter_property_test.go` | the outgoing counter | |
| Tests of go-eebus2mqtt | the fork through the eebus-go fork | features the bridge does not use |

There is no CodeQL analysis and no govulncheck here, and Dependabot alerts are off.

## Accepted by decision

| Decision | Where it is recorded |
| --- | --- |
| Message size is the transport's task | `analysis-docs/detailed-analysis/SPEC_DEVIATIONS.md` |
| The depth of entity addresses is not limited; the specification version is not compared | the same |
| Any one bound client may write; there are no roles beyond the binding | the same |
| One binding per server feature, the first one wins | the same, `AddBinding` |
| Partial reads are answered with the whole data | `processRead` |
| Read requests have no timeout | `analysis-docs/specific-issues/TIMEOUT_IMPLEMENTATION.md` |
| Unknown entity and feature types are kept, without function data | `CreateFunctionData` in `spine/function_data_factory.go` |

Where these documents differ from the code, the code counts. `SPEC_DEVIATIONS.md`
says the first filter of each kind is used and that discovery sends the device
address with each entity; `ExtractFilter` takes the last one and
`NewEntityInformationForNodeManagement` omits the address. `ARCHITECTURE.md` ties
the heartbeat to subscriptions; `SetLocalFeature` in `spine/heartbeat_manager.go`
starts it with the function.

## The model package

74 files, 11,239 lines without tests.

| Part | Lines | Reading |
| --- | --- | --- |
| 39 files without a function: types, JSON and `eebus` tags | 5,685 | declarations only. The tags steer the reflection, so they are compared, not read as code |
| 23 `*_additions.go` files that hold nothing but `UpdateList` methods of one pattern | 1,657 | compare with the pattern |
| 12 files with logic: `update.go`, `collection_operations.go`, `commandframe_additions.go`, `cmd_validation_additions.go`, `eebus_tags.go`, `relationship_helper.go`, `custom.go`, `datagram_additions.go`, `commondatatypes_additions.go`, `nodemanagement_additions.go`, `usecaseinformation_additions.go`, `smartenergymanagementps_additions.go` | 3,897 | completely |

## Slices

The topic letters are those of the method's catalogue: B authorization, E parsers
and wire formats, F injection, I secrets, J concurrency and lifetime, K supply
chain. Lines are without tests.

| # | Slice | Files | Lines | Topics | Last audit |
| --- | --- | --- | --- | --- | --- |
| 1 | Datagrams, discovery and the tree of the remote device | `spine/`: `device_remote.go`, `device_local.go`, `nodemanagement.go`, `nodemanagement_detaileddiscovery.go`, `nodemanagement_usecase.go`, `nodemanagement_destinationlist.go`, `util.go`, `device.go`, `entity.go`, `entity_remote.go`, `feature.go`, `feature_remote.go`, `operations.go`, `const.go`; `model/`: `cmd_validation_additions.go`, `datagram_additions.go` | 2,761 | B, E, F, J | 2026-12-31 (`a0ceaba`) |
| 2 | Bindings, subscriptions, writes and approvals, sending | `spine/`: `feature_local.go`, `binding_manager.go`, `subscription_manager.go`, `nodemanagement_binding.go`, `nodemanagement_subscription.go`, `function_data.go`, `function_data_cmd.go`, `send.go`, `events.go`, `heartbeat_manager.go`, `entity_local.go` | 2,935 | B, E, I, J | 2026-12-31 (`a0ceaba`) |
| 3 | Update rules, filters, reflection, times | the other ten files with logic of `model/`; `util/` | 3,755 | B, E, F, J | 2026-12-31 (`a0ceaba`) |
| 4 | Wiring of the model | `spine/function_data_factory.go`, `model/commandframe.go`, the 23 pattern files; by script over the declarations: each function's type equal in `CmdType`, `FilterType` and the factory, `key` and `writecheck` tags, selector and element fields equal to the entry's | 2,406 read, 5,259 by script | B, E | 2026-12-31 (`a0ceaba`) |
| 5 | Delivery | `.github/workflows/`, `.golangci.yml`, `.mockery.yaml`, `api/.mockery.yaml`, `go.mod`, `go.sum`, the tags of the fork | | K | 2026-12-31 (`a0ceaba`) |

In no slice: `mocks/` (generated, for tests only), `api/` (interfaces and message
types without functions; the reference for slices 1 and 2), `integration_tests/`
and `analysis-docs/` (no shipped code).
