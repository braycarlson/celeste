package celeste

import (
    "encoding/binary"
    "errors"
    "fmt"
    "hash/crc32"
    "os"
    "os/exec"
    "runtime"
    "strconv"
    "strings"
    "syscall"
    "time"
)

const (
    agent_error_path  = "/dev/shm/celeste-agent-error"
    agent_module      = "celeste_agent"
    agent_poll        = 5 * time.Millisecond
    agent_polls_max   = 2000
    agent_ready_path  = "/dev/shm/celeste-agent-ready"
    console_path      = "/dev/console"
    control_event_due = 5
    control_event_wait = 3
    control_port       = 0x505
    control_power_loss = 1
    control_ready      = 2
    details_separator  = " | "
    draw_latch         = 1
    draw_port          = 0x5e0
    entropy_path       = "/dev/urandom"
    event_magic        = 0x32455453454c4543
    event_port         = 0x510
    event_words        = 22
    guidance_port      = 0x5f4
    identifier_length  = 36
    lock_path          = "/dev/shm/celeste-draw"
    message_max        = 1024
    oom_immune_text    = "-1000"
    oom_path           = "/proc/self/oom_score_adj"
    port_path          = "/dev/port"
    power_loss_wait    = time.Second
    power_loss_waits_max = 600
    quiet_path         = "/dev/shm/celeste-quiet"
    quiet_poll         = 50 * time.Millisecond
    quiet_polls_max    = 12000
    reseed_crng        = 0x5207
    seed_port          = 0x508
    unhealed_path      = "/dev/shm/celeste-unhealed"
    window_path        = "/dev/shm/celeste-window"
)

const Err_event_magic event_error = "the event ports read a magic that is not the interface's"
const Err_event_field event_error = "an event field is out of its enumeration"

type Details = string

type Event struct {
    Words [event_words]uint64
}

type Kind int

const (
    Kind_always Kind = iota
    Kind_maximize
    Kind_reachable
    Kind_sometimes
    Kind_unreachable
)

type Reporter struct {
    seen map[string]bool
}

type Word = uint64

type event_error string

func (kind Kind) name() string {
    if kind < Kind_always {
        panic("a property kind must not precede the first kind")
    }

    if kind > Kind_unreachable {
        panic("a property kind must not follow the last kind")
    }

    switch kind {
    case Kind_always:
        return "always"
    case Kind_maximize:
        return "maximize"
    case Kind_reachable:
        return "reachable"
    case Kind_sometimes:
        return "sometimes"
    case Kind_unreachable:
        return "unreachable"
    default:
        panic("unreachable: unexpected property kind")
    }
}

func (failure event_error) Error() string {
    if failure == "" {
        panic("an event error must have a text")
    }

    return string(failure)
}

func (event Event) Kind() uint64 {
    return event.Words[0]
}

func (event Event) Delay_ns() uint64 {
    return event.Words[1]
}

func (event Event) Render() (string, error) {
    var text strings.Builder

    for index, name := range event_fields() {
        word := event.Words[index]
        separator := " "

        if index == 0 {
            separator = ""
        }

        names := event_names(name)

        var value string

        switch {
        case names != nil:
            if word >= uint64(len(names)) {
                return "", fmt.Errorf("%w: %s=%d", Err_event_field, name, word)
            }

            value = names[word]
        case event_signed(index):
            value = strconv.FormatInt(int64(word), 10)
        default:
            value = strconv.FormatUint(word, 10)
        }

        text.WriteString(separator + name + "=" + value)
    }

    return text.String(), nil
}

func (reporter *Reporter) report(line string) error {
    if reporter == nil {
        panic("a reporter must be allocated")
    }

    if !strings.HasPrefix(line, "CELESTE ") {
        panic("a line must start with the name of the protocol")
    }

    if reporter.seen == nil {
        reporter.seen = make(map[string]bool, 64)
    }

    if reporter.seen[line] {
        return nil
    }

    if err := Console(line); err != nil {
        return err
    }

    reporter.seen[line] = true

    return nil
}

func (reporter *Reporter) Always(condition bool, message string, details Details) error {
    if reporter == nil {
        panic("a reporter must be allocated")
    }

    if message == "" {
        panic("a message must hold at least one word")
    }

    outcome := "FAIL"
    suffix := details

    if condition {
        outcome = "PASS"
        suffix = ""
    }

    return reporter.report(line_build("CELESTE ALWAYS ", outcome, message, suffix))
}

func (reporter *Reporter) Eventually(condition bool, message string, details Details) error {
    if reporter == nil {
        panic("a reporter must be allocated")
    }

    if message == "" {
        panic("a message must hold at least one word")
    }

    if err := reporter.Always(condition, message, details); err != nil {
        return err
    }

    if condition {
        return Console("CELESTE EVENTUALLY PASS")
    }

    return Console("CELESTE EVENTUALLY FAIL")
}

func (reporter *Reporter) Never(message string, details Details) error {
    if reporter == nil {
        panic("a reporter must be allocated")
    }

    if message == "" {
        panic("a message must hold at least one word")
    }

    return reporter.report(line_build("CELESTE UNREACHABLE ", "", message, details))
}

func (reporter *Reporter) Reachable(message string) error {
    if reporter == nil {
        panic("a reporter must be allocated")
    }

    if message == "" {
        panic("a message must hold at least one word")
    }

    return reporter.report(line_build("CELESTE REACHABLE ", "", message, ""))
}

func (reporter *Reporter) Sometimes(condition bool, message string) error {
    if reporter == nil {
        panic("a reporter must be allocated")
    }

    if message == "" {
        panic("a message must hold at least one word")
    }

    if !condition {
        return nil
    }

    return reporter.report(line_build("CELESTE SOMETIMES ", "", message, ""))
}

func directions() []string {
    return []string{"both", "requests", "replies"}
}

func event_fields() [event_words]string {
    return [event_words]string{
        "kind",
        "delay_ns",
        "duration_ns",
        "target",
        "choice",
        "restart",
        "restart_delay_ns",
        "clock_jump_ns",
        "clock_slew_ppm",
        "disk_full_slack_kib",
        "memory_immune",
        "memory_kills",
        "network_delay_ns",
        "network_direction",
        "network_jitter_ns",
        "network_link",
        "network_loss_permille",
        "network_peers",
        "network_reorder_permille",
        "pause_tree",
        "thread_choice",
        "throttle_permille",
    }
}

func event_names(name string) []string {
    if name == "" {
        panic("an event field must have a name")
    }

    switch name {
    case "kind":
        return kinds()
    case "network_direction":
        return directions()
    default:
        return nil
    }
}

func event_read(command byte) (Event, error) {
    if command == 0 {
        panic("a command must not be zero")
    }

    var bytes [(event_words + 1) * 8]byte
    var event Event

    if err := exchange(control_port, command, event_port, bytes[:]); err != nil {
        return event, err
    }

    magic := binary.LittleEndian.Uint64(bytes[:8])

    if magic != event_magic {
        return event, fmt.Errorf("%w: %#x", Err_event_magic, magic)
    }

    for index := range event.Words {
        start := (index + 1) * 8

        event.Words[index] = binary.LittleEndian.Uint64(bytes[start : start+8])
    }

    return event, nil
}

func event_signed(index int) bool {
    if index < 0 {
        panic("an event field index must not be negative")
    }

    if index >= event_words {
        panic("an event field index must be below the number of words")
    }

    switch index {
    case 7, 8:
        return true
    default:
        return false
    }
}

func exchange(command_port int64, command byte, read_port int64, out []byte) (err error) {
    if command_port < control_port {
        panic("a command port must not be below the control port")
    }

    if command == 0 {
        panic("a command must not be zero")
    }

    if read_port <= control_port {
        panic("a read port must be above the control port")
    }

    if len(out) == 0 {
        panic("an exchange must read at least one byte")
    }

    lock, err := lock_take()
    if err != nil {
        return err
    }
    defer func() {
        err = errors.Join(err, lock_drop(lock))
    }()

    port, err := os.OpenFile(port_path, os.O_RDWR, 0)
    if err != nil {
        return err
    }
    defer func() {
        err = errors.Join(err, port.Close())
    }()

    if _, err := port.WriteAt([]byte{command}, command_port); err != nil {
        return err
    }

    if _, err := port.ReadAt(out, read_port); err != nil {
        return err
    }

    return nil
}

func kinds() []string {
    return []string{
        "none",
        "clock_jump",
        "clock_slew",
        "disk_full",
        "kill",
        "memory",
        "network",
        "pause",
        "thread_pause",
        "throttle",
    }
}

func line_build(prefix string, outcome string, message string, details Details) string {
    if !strings.HasPrefix(prefix, "CELESTE ") {
        panic("a line must start with the name of the protocol")
    }

    if strings.Contains(outcome, " ") {
        panic("an outcome must be one word")
    }

    if message == "" {
        panic("a message must hold at least one word")
    }

    var line strings.Builder

    line.WriteString(prefix)

    if outcome != "" {
        line.WriteString(outcome)
        line.WriteByte(' ')
    }

    line.WriteString(message_clean(message))

    if details != "" {
        line.WriteString(details_separator)
        line.WriteString(strings.ReplaceAll(details, "\n", " "))
    }

    return line.String()
}

func lock_drop(lock int) error {
    if lock < 0 {
        panic("a lock must be open")
    }

    return errors.Join(syscall.Flock(lock, syscall.LOCK_UN), syscall.Close(lock))
}

func lock_take() (int, error) {
    lock, err := syscall.Open(lock_path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_CLOEXEC, 0o666)
    if err != nil {
        return -1, fmt.Errorf("open %s: %w", lock_path, err)
    }

    if err := syscall.Flock(lock, syscall.LOCK_EX); err != nil {
        return -1, errors.Join(err, syscall.Close(lock))
    }

    return lock, nil
}

func message_clean(message string) string {
    if strings.TrimSpace(message) == "" {
        panic("a message must hold at least one word")
    }

    joined := strings.Join(strings.Fields(message), " ")

    if len(joined) > message_max {
        panic("a message holds at most 1024 bytes")
    }

    return strings.ReplaceAll(joined, "|", "/")
}

func write_locked(port_first int64, bytes []byte) (err error) {
    if port_first <= control_port {
        panic("a written port must be above the control port")
    }

    if len(bytes) == 0 {
        panic("a write must hold at least one byte")
    }

    lock, err := lock_take()
    if err != nil {
        return err
    }
    defer func() {
        err = errors.Join(err, lock_drop(lock))
    }()

    port, err := os.OpenFile(port_path, os.O_WRONLY, 0)
    if err != nil {
        return err
    }
    defer func() {
        err = errors.Join(err, port.Close())
    }()

    _, err = port.WriteAt(bytes, port_first)

    return err
}

func Ack(identifier string) error {
    if len(identifier) != identifier_length {
        panic("an acknowledgement identifier must be a UUID")
    }

    return Console("CELESTE ACK " + identifier)
}

func Agent_spawn() error {
    agent := exec.Command("python3", "-m", agent_module)

    agent.Stdout = os.Stdout
    agent.Stderr = os.Stderr

    return agent.Start()
}

func agent_wait() error {
    for poll := 0; poll < agent_polls_max; poll++ {
        if _, err := os.Stat(agent_ready_path); err == nil {
            return nil
        }

        if _, err := os.Stat(agent_error_path); err == nil {
            return nil
        }

        time.Sleep(agent_poll)
    }

    unready := fmt.Sprintf(
        "CELESTE AGENT ERROR the agent was not ready within %d polls of %s",
        agent_polls_max,
        agent_poll,
    )

    if err := Console(unready); err != nil {
        return err
    }

    return os.WriteFile(agent_error_path, nil, 0o644)
}

func Below(limit uint64) (uint64, error) {
    if limit == 0 {
        panic("a draw below zero has no value to return")
    }

    word, err := Random()
    if err != nil {
        return 0, err
    }

    return Word_below(word, limit), nil
}

func Boolean() (bool, error) {
    word, err := Random()
    if err != nil {
        return false, err
    }

    return Word_boolean(word), nil
}

func Checked() error {
    return Console("CELESTE CHECK DONE")
}

func Console(line string) (err error) {
    if line == "" {
        panic("a console line must not be empty")
    }

    Coverage_scan()

    console, err := os.OpenFile(console_path, os.O_WRONLY|syscall.O_NOCTTY, 0)
    if err != nil {
        return err
    }
    defer func() {
        err = errors.Join(err, console.Close())
    }()

    _, err = console.WriteString(line + "\n")

    return err
}

func Control(command byte) (err error) {
    if command == 0 {
        panic("a command must not be zero")
    }

    port, err := os.OpenFile(port_path, os.O_WRONLY, 0)
    if err != nil {
        return err
    }
    defer func() {
        err = errors.Join(err, port.Close())
    }()

    _, err = port.WriteAt([]byte{command}, control_port)

    return err
}

func Cpus_count() int {
    return max(runtime.NumCPU(), 1)
}

func Declare(properties map[string]Kind, order []string) error {
    if len(properties) != len(order) {
        panic("the order must name each property once")
    }

    for _, message := range order {
        kind, declared := properties[message]

        if !declared {
            panic("a declared message must be in the property table")
        }

        if err := Console(line_build("CELESTE DECLARE ", kind.name(), message, "")); err != nil {
            return err
        }
    }

    return nil
}

func Entropy_mix(value Word) (err error) {
    pool, err := os.OpenFile(entropy_path, os.O_WRONLY, 0)
    if err != nil {
        return err
    }
    defer func() {
        err = errors.Join(err, pool.Close())
    }()

    var bytes [8]byte

    binary.LittleEndian.PutUint64(bytes[:], value)

    if _, err := pool.Write(bytes[:]); err != nil {
        return err
    }

    _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, pool.Fd(), reseed_crng, 0)

    if errno != 0 {
        return errno
    }

    return nil
}

func Event_due() (Event, error) {
    return event_read(control_event_due)
}

func Event_wait() (uint64, error) {
    event, err := event_read(control_event_wait)
    if err != nil {
        return 0, err
    }

    return event.Delay_ns(), nil
}

func Eventually_ns() uint64 {
    value, err := strconv.ParseUint(os.Getenv("CELESTE_EVENTUALLY_NS"), 10, 64)
    if err != nil {
        return 0
    }

    return value
}

func Maximize(message string, value Word) error {
    if message == "" {
        panic("a message must hold at least one word")
    }

    var bytes [12]byte

    binary.LittleEndian.PutUint32(bytes[:4], crc32.ChecksumIEEE([]byte(message_clean(message))))
    binary.LittleEndian.PutUint64(bytes[4:], value)

    return write_locked(guidance_port, bytes[:])
}

func Note(message string) error {
    if message == "" {
        panic("a message must hold at least one word")
    }

    return Console(line_build("CELESTE NOTE ", "", message, ""))
}

func Oom_immune() error {
    return os.WriteFile(oom_path, []byte(oom_immune_text), 0o644)
}

func Power_loss() error {
    if err := Control(control_power_loss); err != nil {
        return err
    }

    for wait := 0; wait < power_loss_waits_max; wait++ {
        time.Sleep(power_loss_wait)
    }

    return nil
}

func Present(identifier string) error {
    if len(identifier) != identifier_length {
        panic("an acknowledgement identifier must be a UUID")
    }

    return Console("CELESTE PRESENT " + identifier)
}

func Quiet_wait() bool {
    for poll := 0; poll < quiet_polls_max; poll++ {
        if _, err := os.Stat(quiet_path); err == nil {
            return true
        }

        if _, err := os.Stat(agent_error_path); err == nil {
            return false
        }

        if _, err := os.Stat(unhealed_path); err == nil {
            return false
        }

        time.Sleep(quiet_poll)
    }

    return false
}

func Random() (uint64, error) {
    var bytes [8]byte

    Coverage_scan()

    if err := exchange(draw_port, draw_latch, draw_port+1, bytes[:]); err != nil {
        return 0, err
    }

    return binary.LittleEndian.Uint64(bytes[:]), nil
}

func Ready(agent bool) (uint64, error) {
    if err := Console(fmt.Sprintf("CELESTE CPUS %d", Cpus_count())); err != nil {
        return 0, err
    }

    if err := Oom_immune(); err != nil {
        return 0, err
    }

    if agent {
        if err := Agent_spawn(); err != nil {
            return 0, err
        }

        if err := agent_wait(); err != nil {
            return 0, err
        }
    }

    if err := Control(control_ready); err != nil {
        return 0, err
    }

    run_seed, err := Seed()
    if err != nil {
        return 0, err
    }

    if err := Entropy_mix(run_seed); err != nil {
        return 0, err
    }

    if err := os.WriteFile(window_path, nil, 0o644); err != nil {
        return 0, err
    }

    return run_seed, nil
}

func Seed() (value uint64, err error) {
    var bytes [8]byte

    port, err := os.OpenFile(port_path, os.O_RDONLY, 0)
    if err != nil {
        return 0, err
    }
    defer func() {
        err = errors.Join(err, port.Close())
    }()

    if _, err := port.ReadAt(bytes[:], seed_port); err != nil {
        return 0, err
    }

    return binary.LittleEndian.Uint64(bytes[:]), nil
}

func Step(message string) error {
    if message == "" {
        panic("a message must hold at least one word")
    }

    return Console(line_build("CELESTE STEP ", "", message, ""))
}

func Word_below(word Word, limit uint64) uint64 {
    if limit == 0 {
        panic("a draw below zero has no value to return")
    }

    high, _ := multiply_high(word, limit)

    if high >= limit {
        panic("a mapped word must stay below its limit")
    }

    return high
}

func Word_boolean(word Word) bool {
    return word>>63 == 1
}

func multiply_high(a Word, b Word) (uint64, uint64) {
    a_low := a & 0xffffffff
    a_high := a >> 32
    b_low := b & 0xffffffff
    b_high := b >> 32
    low_low := a_low * b_low
    low_high := a_low * b_high
    high_low := a_high * b_low
    high_high := a_high * b_high
    middle := (low_low >> 32) + (low_high & 0xffffffff) + (high_low & 0xffffffff)
    high := high_high + (low_high >> 32) + (high_low >> 32) + (middle >> 32)
    low := (middle << 32) | (low_low & 0xffffffff)

    if low != a*b {
        panic("the low word must equal the wrapped product")
    }

    if high > min(a, b) {
        panic("the high word must not exceed a factor")
    }

    return high, low
}
