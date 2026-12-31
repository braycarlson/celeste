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

<p align="center">
    <a href="https://braycarlson.github.io/celeste/"><strong>Website</strong></a>
    &middot;
    <a href="guest/interface.md"><strong>Guest Interface</strong></a>
</p>

<br>

celeste runs a Linux guest on KVM and derives the clock, interrupts and random numbers from a seed. The execution is deterministic, and a failure can be reproduced from its seed. Each run injects faults such as disk errors, torn writes, process failures and network partitions. The guest is then powered off and restarted, and celeste verifies that no acknowledged write was lost. SDKs are available for Go, Python, Rust and Zig.
