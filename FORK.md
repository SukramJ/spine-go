# SukramJ/spine-go — fork notes

This fork exists only to pin fixes for
[go-eebus2mqtt](https://github.com/SukramJ/go-eebus2mqtt) until upstream
carries an equivalent. It is not a development fork; report issues upstream
at [enbility/spine-go](https://github.com/enbility/spine-go).

Branch `eebus2mqtt` = upstream tag `v0.8.0` plus these commits by
andig, cherry-picked with `-x` from andig/spine-go (the tree evcc builds
with, see evcc's `go.mod`):

| Upstream fork commit | Subject |
| --- | --- |
| 668005b | fix: defer subscription and binding requests received before discovery (enbility/spine-go#98) |
| f9663e2 | chore: drop dead nil check, dedupe test helpers, cover the deferred limit |
| e23ab85 | refactor: gate the deferral in ProcessCmd instead of a Message flag |
| 3757d61 | test: cover binding deferral, align the early fixture with the issue trace |
| cf9c890 | fix(spine): keep unchanged features on repeated detailed discovery |

and these of our own:

| Change | Why |
| --- | --- |
| a detailed discovery entry without address, type or role is ignored | it panicked (`unmarshalFeature`); over SHIP that closes the connection |
| subscriptions and bindings are changed under a lock | two concurrent requests, one of each side, overwrote each other: an acknowledged entry was lost |
| a write without `msgCounter` is refused, `ApproveOrDenyWrite` ignores a message without one | the approval of such a write panicked on a goroutine nobody recovers; there is no result, as it could not refer to the write |
| approvals are counted per write, also when several of one device wait; a timeout and a disconnect forget them | the first approval of a write dropped the counts of the others, which then timed out |
| `UpdateList` leaves the given list unchanged, also with `persist` false | a refused write had already changed the stored entries |
| a remote delete filter can't name a `key` or `writecheck` field; the write is refused | the entry could not be addressed or written any more |
| a selector does not match an entry without the selected field; addresses are compared by content; a selector with an empty list changes nothing | all three panicked |
| times with an offset (`+01:00`) are read, for `DateType` and `TimeType` as well | they were an error, or the offset was dropped; the specification asks for UTC, a reader can be tolerant |
| `TimePeriodType.GetDuration` accepts a `startTime` that is not in the future; a relative `endTime` beside it is kept as a point in time | the period could not be read, and its remaining time did not run. A period that starts later is still an error |
| a duration beyond `time.Duration` is an error | it was read as some other duration |
| entity 0 and its NodeManagement feature stay known whatever a discovery message lists; `UseCases` returns nil without them | `UseCases` panicked |
| a discovery reply is refused if its device address is the local one, belongs to another connected device, or differs from the one the device gave before | bindings, subscriptions and notifications name a device by its address only |
| a device can add and remove only its own bindings and subscriptions; others are answered with error 1 | the requesting device was not compared with the addresses |
| the content of a `reply` is not answered with an error result | only the transmission of a reply is acknowledged (SPINE protocol specification V1.3.0, 5.2.4) |
| a write is stored and answered after the lock on the waiting writes is released; a verdict counts only for the message it was given for | a connection that ended while the answer was sent locked the feature for good; a late verdict counted for a later write with the same `msgCounter` |
| a write with the `msgCounter` of one of the same device that still waits for its verdict is ignored, without a result | approvals of both were counted together, so it was stored without a verdict. SPINE (5.2.3.1) asks senders not to reuse a counter that waits for its response; a result would be taken for the one of the first write. Once that is answered, the counter can be used again |
| no lock is held while the handlers of an event run | a connection that ended while the requests after a discovery were sent stopped the events of all devices |
| the operations, description and response delay of a feature are read and changed under a lock, and a map of operations is not changed after it was given out; a supported function without a name is skipped | a repeated discovery filled the map while other goroutines read it, which ends the process |
| one remote device can have 256 entities, 1024 features, 1024 subscriptions and 1024 bindings (`spine/remote_limits.go`); further entities and features are ignored, further subscriptions and bindings are answered with error 1 | there was no limit, and everything is kept until the device disconnects |
| a partial update of SmartEnergyManagementPs adds an unknown sequence, slot or value only below one entry, named by its key or the only one; below several it updates what they have | without a parent key it was added to each of them, so a few messages multiplied the stored data |
| a value of a SmartEnergyManagementPs time slot without `slotNumber` is found by its type | every update added it once more |

Tags: `v0.8.0-sukramj.N`. The module path stays `github.com/enbility/spine-go`;
consumers use a `replace` directive. License: MIT, unchanged (see LICENSE).
