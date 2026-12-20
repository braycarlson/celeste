<p align="center">
    <picture>
        <source media="(prefers-color-scheme: dark)" srcset="assets/celeste-stack-mono-outline-on-dark.svg">
        <source media="(prefers-color-scheme: light)" srcset="assets/celeste-stack-outline-on-light.svg">
        <img alt="celeste" src="assets/celeste-stack-outline-on-light.svg" width="240">
    </picture>
</p>

<p align="center">
    <em>A hypervisor for deterministic simulation testing.</em>
</p>

<p align="center">
    <a href="build.zig.zon"><img alt="zig" src="https://img.shields.io/badge/zig-0.17.1%2B-blue.svg?style=flat-square"></a>
    <a href="https://docs.kernel.org/virt/kvm/"><img alt="kvm" src="https://img.shields.io/badge/linux-kvm-blue.svg?style=flat-square"></a>
    <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-MIT-blue.svg?style=flat-square"></a>
</p>

<br>

A hypervisor for deterministic simulation testing. The hypervisor runs a Linux guest on KVM and derives each clock, interrupt, and random draw from one seed, so a run replays exactly and a failure reproduces on the first try. Each seed injects faults such as disk errors, torn writes, clock jumps, process kills, and network partitions, then cuts the power, reboots the guest, and checks that no acknowledged write was lost. A guided search forks from snapshots to reach new behavior, and a failure shrinks to the faults that caused it. The guest interface is language-agnostic, with SDKs for C, Go, Python, Rust, and Zig, and the host needs an Intel processor or an AMD Zen 2 or newer.
