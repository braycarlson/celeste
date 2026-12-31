const std = @import("std");

const assert = std.debug.assert;

const Artifact = struct {
    name: []const u8,
    root: []const u8,
};

const Context = struct {
    builder: *std.Build,
    filters: []const []const u8,
    optimize: std.lang.Optimize,
    steps: Steps,
    target: std.Build.ResolvedTarget,
};

const Steps = struct {
    check: *std.Build.Step,
    continuous_integration: *std.Build.Step,
    guest: *std.Build.Step,
    images: *std.Build.Step,
    images_kernel: *std.Build.Step,
    run: *std.Build.Step,
    test_all: *std.Build.Step,
    test_format: *std.Build.Step,
    test_unit: *std.Build.Step,
};

const artifact_guest: Artifact = .{
    .name = "conformance-zig",
    .root = "tests/conformance/zig/main.zig",
};

const artifact_main: Artifact = .{ .name = "celeste", .root = "src/main.zig" };
const coverage_source = "guest/sdk/c/coverage.c";
const format_paths = [_][]const u8{ "build.zig", "src" };
const guest_query: std.Target.Query = .{ .cpu_arch = .x86_64, .os_tag = .linux, .abi = .musl };
const ports_root = "src/ports.zig";
const sdk_root = "guest/sdk/zig/celeste.zig";

comptime {
    assert(format_paths.len == 2);
}

pub fn build(builder: *std.Build) void {
    assert(builder.graph.host.result.ptrBitWidth() == 64);

    const filters = builder.option(
        []const []const u8,
        "test-filter",
        "Skip tests that do not match any filter",
    ) orelse &.{};

    const context = Context{
        .builder = builder,
        .filters = filters,
        .optimize = builder.standardOptimizeOption(.{ .preferred_optimize_mode = null }),
        .steps = steps_declare(builder),
        .target = builder.standardTargetOptions(.{ .whitelist = null, .default_target = .{} }),
    };

    assert(context.target.result.os.tag == .linux);

    const guest = guest_executable(&context);

    add_check(&context, guest);
    add_format(&context);
    add_guest(&context, guest);
    add_images(&context, guest);
    add_run(&context);
    add_unit_tests(&context);

    context.steps.continuous_integration.dependOn(context.steps.check);
    context.steps.continuous_integration.dependOn(context.steps.test_format);
}

fn steps_declare(builder: *std.Build) Steps {
    assert(builder.graph.host.result.ptrBitWidth() == 64);

    const result = Steps{
        .check = builder.step("check", "Compile every artifact without running it"),
        .continuous_integration = builder.step("ci", "Compile every artifact and check the format"),
        .guest = builder.step("guest", "Build the guest programs"),
        .images = builder.step("images", "Build the base image and test guest disks with Docker"),
        .images_kernel = builder.step(
            "images:kernel",
            "Build the kernel and the bare rootfs with Docker",
        ),
        .run = builder.step("run", "Run a simulation: zig build run -- <file.zon>"),
        .test_all = builder.step("test", "Run every test suite and the format check"),
        .test_format = builder.step("test:fmt", "Check that every source file is formatted"),
        .test_unit = builder.step("test:unit", "Run the unit tests and the tidy check"),
    };

    assert(result.check != result.test_all);
    assert(result.images != result.images_kernel);

    return result;
}

fn main_module(context: *const Context) *std.Build.Module {
    assert(artifact_main.root.len > 0);
    assert(context.target.result.ptrBitWidth() == 64);

    const ports = ports_module(context, context.target, context.optimize);

    return context.builder.createModule(.{
        .root_source_file = context.builder.path(artifact_main.root),
        .target = context.target,
        .optimize = context.optimize,
        .imports = &.{
            .{ .name = "celeste", .module = sdk_module(context, ports) },
            .{ .name = "ports", .module = ports },
        },
    });
}

fn ports_module(
    context: *const Context,
    target: std.Build.ResolvedTarget,
    optimize: std.lang.Optimize,
) *std.Build.Module {
    assert(target.result.ptrBitWidth() == 64);
    assert(ports_root.len > 0);

    return context.builder.createModule(.{
        .root_source_file = context.builder.path(ports_root),
        .target = target,
        .optimize = optimize,
    });
}

fn sdk_module(context: *const Context, ports: *std.Build.Module) *std.Build.Module {
    assert(ports.optimize != null);
    assert(ports.resolved_target != null);

    return context.builder.createModule(.{
        .root_source_file = context.builder.path(sdk_root),
        .target = ports.resolved_target,
        .optimize = ports.optimize,
        .imports = &.{.{ .name = "ports", .module = ports }},
    });
}

fn guest_executable(context: *const Context) *std.Build.Step.Compile {
    assert(artifact_guest.name.len > 0);
    assert(guest_query.os_tag == .linux);

    const target = context.builder.resolveTargetQuery(guest_query);
    const ports = ports_module(context, target, .safe);

    const result = context.builder.addExecutable(.{
        .name = artifact_guest.name,
        .root_module = context.builder.createModule(.{
            .root_source_file = context.builder.path(artifact_guest.root),
            .target = target,
            .optimize = .safe,
            .link_libc = true,
            .imports = &.{.{ .name = "celeste", .module = sdk_module(context, ports) }},
        }),
    });

    result.sanitize_coverage_trace_pc_guard = true;

    result.root_module.addCSourceFile(.{
        .file = context.builder.path(coverage_source),
        .flags = &.{"-std=c11"},
    });

    return result;
}

fn main_executable(context: *const Context) *std.Build.Step.Compile {
    assert(artifact_main.name.len > 0);
    assert(artifact_main.root.len > 0);

    return context.builder.addExecutable(.{
        .name = artifact_main.name,
        .root_module = main_module(context),
    });
}

fn unit_tests(context: *const Context, root: *std.Build.Module) *std.Build.Step.Compile {
    assert(context.filters.len < 64);
    assert(root.root_source_file != null);

    return context.builder.addTest(.{
        .name = "unit_tests",
        .root_module = root,
        .filters = context.filters,
    });
}

fn unit_tests_roots(context: *const Context) [2]*std.Build.Module {
    assert(context.target.result.ptrBitWidth() == 64);
    assert(sdk_root.len > 0);

    const ports = ports_module(context, context.target, context.optimize);

    return .{ main_module(context), sdk_module(context, ports) };
}

fn docker(context: *const Context, arguments: []const []const u8) *std.Build.Step.Run {
    assert(arguments.len > 0);
    assert(arguments.len < 16);

    const run = context.builder.addSystemCommand(&.{ "docker", "build" });

    run.addArgs(arguments);
    run.setCwd(context.builder.path("."));
    run.has_side_effects = true;

    return run;
}

fn add_check(context: *const Context, guest: *std.Build.Step.Compile) void {
    assert(context.steps.check != context.steps.test_all);
    assert(guest.kind == .exe);

    context.steps.check.dependOn(&guest.step);
    context.steps.check.dependOn(&main_executable(context).step);

    for (unit_tests_roots(context)) |root| {
        context.steps.check.dependOn(&unit_tests(context, root).step);
    }
}

fn add_format(context: *const Context) void {
    assert(format_paths.len > 0);
    assert(context.steps.test_format != context.steps.test_all);

    const format = context.builder.addFmt(.{
        .paths = context.builder.pathList(&format_paths),
        .check = true,
    });

    context.steps.test_format.dependOn(&format.step);
    context.steps.test_all.dependOn(&format.step);
}

fn add_guest(context: *const Context, guest: *std.Build.Step.Compile) void {
    assert(context.steps.guest != context.steps.check);
    assert(guest.kind == .exe);

    const install = context.builder.addInstallArtifact(guest, .{
        .dest_dir = .{ .override = .{ .custom = "guest" } },
        .pdb_dir = .default,
        .compiler_rt_dyn_lib_dir = .default,
        .h_dir = .default,
        .implib_dir = .default,
        .dylib_symlinks = null,
        .dest_sub_path = null,
    });

    context.steps.guest.dependOn(&install.step);
}

fn add_images(context: *const Context, guest: *std.Build.Step.Compile) void {
    assert(context.steps.images != context.steps.images_kernel);
    assert(guest.kind == .exe);

    const base = docker(context, &.{ "--target", "base", "-t", "celeste-base", "guest" });
    const disk = docker(context, &.{ "--target", "base-image", "-o", "images", "guest" });
    const ext4 = docker(context, &.{ "--target", "ext4-tools", "-t", "celeste-ext4", "guest" });
    const kernel = docker(context, &.{ "-o", "images", "guest" });
    const ledger = docker(context, &.{ "-o", "images", "tests/fixtures/ledger" });

    const conformance = docker(context, &.{
        "--build-context",
        "conformance=tests/conformance",
        "--build-context",
    });

    const programs = context.builder.addWriteFiles();

    _ = programs.addCopyFile(guest.getEmittedBin(), artifact_guest.name);

    conformance.addPrefixedDirectoryArg("guests=", programs.getDirectory());
    conformance.addArgs(&.{ "-f", "tests/conformance/Dockerfile", "-o", "images", "guest" });

    for ([_]*std.Build.Step.Run{ conformance, ledger }) |image| {
        image.step.dependOn(&base.step);
        image.step.dependOn(&ext4.step);
    }

    context.steps.images.dependOn(&conformance.step);
    context.steps.images.dependOn(&disk.step);
    context.steps.images.dependOn(&ledger.step);
    context.steps.images_kernel.dependOn(&kernel.step);
}

fn add_run(context: *const Context) void {
    assert(context.steps.run != context.steps.check);
    assert(artifact_main.root.len > 0);

    const main = main_executable(context);
    const run = context.builder.addRunArtifact(main);

    context.builder.installArtifact(main);
    run.addPassthruArgs();

    context.steps.run.dependOn(&run.step);
}

fn add_unit_tests(context: *const Context) void {
    assert(context.steps.test_unit != context.steps.test_all);
    assert(artifact_main.root.len > 0);

    for (unit_tests_roots(context)) |root| {
        const run = context.builder.addRunArtifact(unit_tests(context, root));

        run.setCwd(context.builder.path("."));
        run.has_side_effects = true;

        context.steps.test_unit.dependOn(&run.step);
        context.steps.test_all.dependOn(&run.step);
    }
}
