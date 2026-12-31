# Guest Interface

This page specifies the interface between a guest and celeste. A guest is a disk image that contains Linux and your project. The interface is only required to test a project without an SDK, or to write an SDK for another language.

The Go, Python, Rust and Zig SDKs in `guest/sdk` implement this interface.

## Example

This `run` script does not use an SDK. It writes a file, prints an acknowledgement and triggers a power loss:

```sh
#!/bin/sh
id=00000000-0000-4000-8000-000000000001

printf '\002' | dd of=/dev/port bs=1 seek=1285 2>/dev/null

echo "$id" > /var/lib/order
sync
echo "CELESTE ACK $id"

printf '\001' | dd of=/dev/port bs=1 seek=1285 2>/dev/null
```

The first `dd` command writes `2` to the control port, `0x505` (1285), when the workload is ready. The second `dd` command writes `1`, and celeste powers off the machine.

The machine is then restarted, and this `check` script verifies that the file was persisted:

```sh
#!/bin/sh
if [ -s /var/lib/order ]; then
    echo "CELESTE PRESENT $(cat /var/lib/order)"
fi

echo "CELESTE CHECK DONE"
```

If you remove `sync`, the file can be lost. The `CELESTE PRESENT` line is then missing, and the run fails.

## Boot

The options of a run are part of the kernel command line. `/init` exports each word that begins with `celeste.` as an environment variable. For example, `celeste.mode=check` is exported as `CELESTE_MODE=check`.

| Variable | Description |
|---|---|
| `CELESTE_MODE` | `run` to start the workload, `check` to verify the data after a power loss, or `halt` to restart immediately. |
| `CELESTE_COVERAGE` | `1` to report coverage. It is not supported by all SDKs. |
| `CELESTE_EVENTUALLY_NS` | The duration of the eventually phase in nanoseconds, or `0` if there is none. It is set from the configuration. |
| `CELESTE_TARGETS` | The names of the fault targets, separated by commas. It is set from the configuration. |
| `CELESTE_LINKS` | The names of the network links, separated by commas. It is set from the configuration. |
| `CELESTE_NODES` | The names of the nodes, separated by spaces. A network namespace is created for each node. Set it in `env`. |
| `CELESTE_FAULTS` | The path of the fault rules. The default is `/opt/project/harness/faults.json`. |

Your project is in `/opt/project`. `/init` runs these files in `/opt/project/harness` in order, and the machine restarts after the last file:

| File | Description |
|---|---|
| `env` | An optional shell script that exports environment variables. |
| `services` | An optional script that starts the services that your project requires, such as a database. |
| `setup` | A script that prepares the project. It only runs on the first boot. |
| `start` | A script that starts your project. Its argument is the mode. |
| `run` | The workload, if the mode is `run`. |
| `check` | The script that verifies the data, if the mode is `check`. |

The directory can also contain these files:

| File | Description |
|---|---|
| `nodes` | The addresses of the nodes in the format of a hosts file. |
| `faults.json` | The [fault rules](#fault-rules). It is required if the configuration has targets or links. |
| `eventually` | A script that verifies that the project recovers after the faults stop. Your workload must run it. |

## Agent

The agent applies the faults inside the guest. It is the Python module `celeste_agent` in `/opt/sdk`, and the `ready` function of an SDK starts it as a child process of the workload. Faults are not applied inside a guest that does not start the agent.

The agent and the SDK use these files in `/dev/shm` to communicate:

| File | Description |
|---|---|
| `celeste-agent-ready` | The agent has started. `ready` then writes `2` to the control port. |
| `celeste-window` | The control port was written. The agent then requests the first event. |
| `celeste-quiet` | All of the faults have stopped, and their effects have been removed. |
| `celeste-unhealed` | All of the faults have stopped, but an effect could not be removed, a target could not be restarted or the disk is read-only. |
| `celeste-agent-error` | The agent has failed. An SDK also creates this file if the agent does not start within 10 seconds. |

A workload waits for `celeste-quiet` before it starts the eventually phase. Do not start the phase if `celeste-unhealed` or `celeste-agent-error` is created instead.

When the faults stop, the agent restarts the targets that have terminated. A target is only restarted if its rule has a `restart` command.

## Ports

Each port is one byte. You can read and write the ports with `/dev/port`, or with `in` and `out` after a call to `ioperm`. A larger value uses consecutive ports and is little-endian.

| Port | Description |
|---|---|
| `0x505` | The control port. |
| `0x508` to `0x50f` | The seed of the run. |
| `0x510` to `0x5df` | The [event block](#event-block). |
| `0x5e0` | The draw port. Write `1` to draw a word. |
| `0x5e1` to `0x5e8` | The word that was drawn. |
| `0x5f0` to `0x5f2` | The index of a location for [coverage](#coverage). It is recorded when the third byte is written. |
| `0x5f4` to `0x5ff` | A CRC-32 and a value for [guidance](#guidance). They are recorded when the last byte is written. |

The control port accepts these values:

| Value | Description |
|---|---|
| `1` | Power off the machine. It is ignored in a debug session, and the workload must not continue after it writes this value. |
| `2` | Start the fault window. |
| `3` | Request the delay before the next event. |
| `4` | Report that all of the faults have stopped. |
| `5` | Request the next event. |

Two processes cannot use the same ports at the same time. Lock `/dev/shm/celeste-draw` with `flock` before you draw a word, request an event or report a value for guidance. Lock `/dev/shm/celeste-coverage` before you report coverage.

## Draws

A draw returns a random 64-bit word. The words depend on the seed, and the same seed returns the same words. The SDKs convert a word to a value with these functions:

| Function | Result |
|---|---|
| `random()` | The word. |
| `below(n)` | A number from 0 to `n - 1`, which is `(word * n) >> 64`. |
| `boolean()` | True if the highest bit of the word is set. |
| `choice(list)` | The element at the index `below(length)`. |

If you write an SDK, use the same conversions. When celeste shrinks a failure it replaces the words with smaller words, and these functions then return smaller values.

## Events

An event describes a fault. The agent requests each event in two steps:

1. Write `3` to the control port and read the event block. Its `delay_ns` is the time to wait.
2. Wait, write `5` to the control port and read the event block again. It contains the event.

If the `kind` of the second block is `none`, there are no more events. Its `delay_ns` is the time that remains in the fault window. A run has at most 64 events.

The agent prints each event as `CELESTE EVENT <fields> END`. The run fails if the line does not match the event.

### Event Block

The event block has 184 bytes. Each field is a 64-bit little-endian integer:

| Field | Description |
|---|---|
| `magic` | `0x32455453454c4543`. A different value means that the ports are not available, or that they use another version of this interface. |
| `kind` | `0` none, `1` clock_jump, `2` clock_slew, `3` disk_full, `4` kill, `5` memory, `6` network, `7` pause, `8` thread_pause or `9` throttle. |
| `delay_ns` | The delay before the event. |
| `duration_ns` | The duration of the event. |
| `target` | The position of the target in the roster, beginning with `1`. It is `0` if there is no target. |
| `choice` | A number that selects one of the processes of the target. |
| `restart` | `1` if a process is restarted after it is killed. |
| `restart_delay_ns` | The delay before the restart. |
| `clock_jump_ns` | The change of the clock. It can be negative. |
| `clock_slew_ppm` | The change in the rate of the clock, in parts per million. It can be negative. |
| `disk_full_slack_kib` | The free space that remains on the disk. |
| `memory_immune` | `1` if the process that uses the memory is ignored by the OOM killer. |
| `memory_kills` | The number of processes that the OOM killer must kill. The agent uses all but 32 MiB of the available memory, and then starts the OOM killer through sysrq. |
| `network_delay_ns` | The latency that is added to the network. |
| `network_direction` | `0` for both directions, `1` for requests or `2` for replies. |
| `network_jitter_ns` | The variation of the latency. |
| `network_link` | The position of the link in the roster, beginning with `1`. It is `0` if there is no link. |
| `network_loss_permille` | The packets that are lost, in thousandths. `1000` is a partition. |
| `network_peers` | A bit mask of the peers in a partition. Bit 0 is the host, and the next bits are the nodes in `CELESTE_NODES`. `0` includes all of the peers. |
| `network_reorder_permille` | The packets that are reordered, in thousandths. |
| `pause_tree` | `1` if the child processes are also paused. |
| `thread_choice` | A number that selects one of the threads of the process. |
| `throttle_permille` | The CPU time that the target can use, in thousandths. |

The `CELESTE EVENT` line contains each field after `magic` as `name=value`, separated by a space. The values of `kind` and `network_direction` are printed as names, and the other values as decimal numbers.

## Roster

The roster contains the processes and the network links that can be affected by a fault. Add it to the configuration as `fault_roster`:

```zon
.fault_roster = .{
    .targets = .{
        .{ .name = "web_worker" },
        .{ .name = "database", .restart = true },
        .{ .kill = false, .name = "workload" },
    },
    .links = .{ "database" },
},
```

| Field | Description |
|---|---|
| `targets` | A list of up to 16 targets. |
| `targets.name` | The name of the target. |
| `targets.kill` | Whether the target can be killed. The default is `true`. All of the targets can be paused and throttled. |
| `targets.restart` | Whether the target can be restarted after it is killed. The default is `false`. |
| `links` | A list of up to 6 names. |

A name is unique and contains 1 to 32 lowercase letters, digits or underscores.

A kill, pause, thread pause or throttle event requires a target, and a network event requires a link. If the roster is empty, these events are replaced with an event of the kind `none`, and the run has no more events.

### Fault Rules

`faults.json` describes how the agent finds each target and link:

```json
{
    "targets": {
        "web_worker": {"parent_pidfile": "/run/gunicorn.pid"},
        "database": {
            "pidfile": "/var/lib/postgresql/17/main/postmaster.pid",
            "restart": ["/opt/project/harness/service", "postgres"]
        },
        "workload": {"workload": true}
    },
    "links": {
        "database": {"port": 5432}
    }
}
```

A target requires at least one of the first six fields. If it has more than one, a process must match all of them:

| Field | Description |
|---|---|
| `pidfile` | The path of a file that contains the ID of the process. |
| `parent_pidfile` | The path of a file that contains the ID of the parent process. The target is its child processes. |
| `program` | The file name of the executable. |
| `command_prefix` | The beginning of the command line. |
| `command_contains` | A list of strings. The command line must contain at least one of them. |
| `workload` | `true` if the target is the workload. |
| `restart` | The command that restarts the target, as a list of arguments. |
| `node_env` | The environment variable that contains the name of the node. A kill, pause or throttle event then affects all of the processes on the node. |

A link has these fields:

| Field | Description |
|---|---|
| `port` | The TCP port of the server. It is required. |
| `node_env` | The environment variable that contains the name of the node. A network event then affects all of the traffic of the node. |

The run fails if a target or link does not have a rule, or if a rule is not valid. If a target does not match a running process, the agent prints `CELESTE FAULT kill <target> absent` and continues with the next event.

## Coverage

An SDK can report the code that is executed. celeste uses the coverage to start new runs from the points where a run reached new code.

Convert the location of the code to a 24-bit index. If the bit at this index is not set in `/dev/shm/celeste-coverage`, set the bit and write the index to the coverage ports. The Python SDK hashes the file, the function and the line number. The compiled SDKs hash the guard number of the `trace-pc-guard` instrumentation in SanitizerCoverage.

## Guidance

A workload can report a value to maximize, such as the number of completed orders. Declare a property of the kind `maximize`, and write the CRC-32 of its message and the value to the guidance ports. celeste stores the highest value of each message, and prioritizes the runs that increase it. A run can use up to 16 messages.

## Console

A result is a line on the serial console that begins with `CELESTE`. Write each line to `/dev/console` with a single call to `write`, because other processes also use the console. If a line begins with other text, the text before `CELESTE` is ignored.

These lines determine the result of a run:

| Line | Description |
|---|---|
| `CELESTE DECLARE <kind> <message>` | Declares a property. The kind is `always`, `sometimes`, `reachable`, `unreachable` or `maximize`. A run can declare up to 256 properties. |
| `CELESTE ACK <uuid>` | A write was acknowledged. |
| `CELESTE PRESENT <uuid>` | An acknowledged write was found after the power loss. The run fails if this line is missing for an acknowledged write. |
| `CELESTE ALWAYS PASS <message>` | An `always` property was true. |
| `CELESTE ALWAYS FAIL <message> \| <details>` | An `always` property was false. The details are optional. |
| `CELESTE SOMETIMES <message>` | A `sometimes` property was true. |
| `CELESTE REACHABLE <message>` | A `reachable` property was reached. |
| `CELESTE UNREACHABLE <message> \| <details>` | An `unreachable` property was reached. The run fails. |
| `CELESTE EVENT <fields> END` | The agent received an event. |
| `CELESTE EVENTUALLY PASS` or `CELESTE EVENTUALLY FAIL` | The result of the eventually phase. |
| `CELESTE AGENT ERROR <text>` | The agent failed. The run fails. |
| `CELESTE SERVICES EXIT <code>` | The exit code of `services`. If it is not zero, the run fails with `HarnessFailed` and is not shrunk. |
| `CELESTE SETUP EXIT <code>` | The exit code of `setup`. If it is not zero, the run fails with `HarnessFailed` and is not shrunk. |
| `CELESTE CHECK DONE` | The check is complete. The run fails if this line is missing. |

A message is one line of up to 1,024 bytes, and it cannot contain `|`.

These lines are informational:

| Line | Description |
|---|---|
| `CELESTE GUEST UP` | `/init` has started. |
| `CELESTE CPUS <n>` | The number of processors. |
| `CELESTE FAULT ...` | A fault was applied, removed or not available. |
| `CELESTE KERNEL ...` | A disk, filesystem or OOM message from the kernel log. |
| `CELESTE QUIET` | The faults have stopped. |
| `CELESTE STEP <text>` | A step of the workload has started. |
| `CELESTE NOTE <text>` | A message from the workload. |

## Terms

The SDKs use these terms in the names of their functions. Use the same names if you write an SDK.

| Term | Description |
|---|---|
| `seed` | The number that determines the draws and the faults of a run. The same seed returns the same run on the same hardware. |
| `run` | The boot that starts the workload. It ends with a power loss. |
| `check` | The boot after the power loss. It verifies the data. |
| `draw` | A random 64-bit word from the seed. |
| `property` | A condition that a run verifies. It has a kind and a message. |
| `message` | The text that identifies a property, a step or a note. |
| `details` | Additional text after the message of a failed property. |
| `ack` | Reports that a write was acknowledged. |
| `present` | Reports that an acknowledged write was found in the check. |
| `ready` | Starts the agent and the fault window. |
| `fault` | A failure that the agent causes, such as a killed process or a network partition. |
| `target` | A process that can be affected by a fault. |
| `link` | A TCP port that can be affected by a network fault. |
| `quiet` | The point where all of the faults have stopped. |
| `eventually` | The phase after `quiet` that verifies that the project recovers. |
| `step` | A part of the workload. |
| `note` | An informational message that does not affect the result. |
| `transcript` | The console output of a run. |
| `report` | A JSON file with the result of each seed. |
| `reproducer` | A `.zon` file that repeats a failure with the smallest known input. |
