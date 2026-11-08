# ts-plus documentation guide

This directory documents the ts-plus port to TypeScript-Go. The port adds ts-plus compiler features to TypeScript-Go.

## Implementation records

The [`implementation/`](implementation/) directory records the work for each step of the port. Each record describes its changes and validation.

| Step | Work |
| --- | --- |
| [0](implementation/step-0/implementation.md) | Establish the compatibility and test foundation. |
| [1](implementation/step-1/implementation.md) | Define metadata, checker results, and preparation for output and editor requests. |
| [2](implementation/step-2/implementation.md) | Extract source annotations, build the program index, and add three-state enablement. An annotation is a comment that gives the compiler an instruction. |
| [3](implementation/step-3/implementation.md) | Load compiler options, the bundled library, and external metadata. Track input dependencies for project invalidation. |
| [4](implementation/step-4/implementation.md) | Register extensions and tagged types. Resolve companion and global names, and track their source files. |
| [5](implementation/step-5/implementation.md) | Check generic data-first fluent calls and turn selected operations into JavaScript. Test declaration and runtime round trips. |
| [6](implementation/step-6/implementation.md) | Extend checking and JavaScript output to the other extension forms. |
| [7](implementation/step-7/implementation.md) | Add implicit derivation, automatic arguments, and lazy conversion. Test declaration and runtime round trips. |
| [8](implementation/step-8/implementation.md) | Add macros, pipeables, `Do`/`Bind`, trace arguments, and macro-import cleanup. |
| [9](implementation/step-9/implementation.md) | Preserve declaration metadata and imports. Support inferred annotations, export aliases, script scope, and declarations from external projects. |
| [10](implementation/step-10/implementation.md) | Turn valid tail-recursive calls into loops. Add diagnostics for unsafe cases and runtime tests. |
| [11](implementation/step-11/implementation.md) | Add editor support for completions, hover, signatures, definitions, references, highlights, and rename safety. |
| [12](implementation/step-12/implementation.md) | Track input changes and integrate them with incremental builds. Test reused results against fresh results. |
| [13](implementation/step-13/implementation.md) | Add diagnostics for Node transformers, packaged compiler smoke tests, and ts-plus attribution. |
| [14](implementation/step-14/implementation.md) | Add integrated coverage, CI gates, compatibility mapping, performance workloads, and fixes found during integration. The record separates completed checks from outstanding gates. |

The implementation directory also contains records for later changes:

- [Reference discovery](implementation/demand-driven-references.md) and [syntax diagnostics](implementation/demand-driven-syntax-diagnostics.md).
- [Declaration metadata indexing](implementation/indexed-declaration-metadata.md) and [native operator discovery](implementation/native-operator-discovery.md).
- [Missing inputs under symbolic links](implementation/negative-input-symlinks.md), [replay provenance](implementation/replay-provenance.md), and [transient control-flow replay](implementation/transient-flow-replay.md).
- [Dedicated semantic diagnostics](implementation/semantic-diagnostic-catalog.md).

## Reviews and specifications

The [`reviews/`](reviews/) directory contains assessments of the port and its use:

- [Architecture and style review](reviews/architecture-review.md) describes the port at `85cc7b66d6`. Later implementation records document follow-up changes.
- [Port code and style review](reviews/port-style-review.md) reviews the port through `d2f96c5349`.
- [fncts compatibility assessment](reviews/fncts-compatibility.md) records the migration and its validation.
- [fncts build performance investigation](reviews/fncts-build-performance.md) records the slowdown and its fix.

The [`specs/`](specs/) directory contains the [draft for port style fixes](specs/port-style-fixes.md). It covers items 1 through 10 of the port style review.

The [source inventory](source-inventory.md) tracks source files, diagnostics, feature obligations, and planned step ownership.

## Source compiler reference

The [ts-plus design specification](../../../tsplus/docs/tsplus/README.md) describes the source compiler. Use it as the compatibility reference, not as a record of the Go port's status.

The [port plan](../../../tsplus/docs/tsplus/06-typescript-go-port-plan.md) describes the planned implementation sequence and compatibility decisions.
